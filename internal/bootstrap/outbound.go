package bootstrap

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"adv/internal/config"
	"adv/pkg/proxypool"
)

type proxyKey struct{}

type proxyTransport struct {
	pool   *proxypool.Pool
	base   *http.Transport
	tracer trace.Tracer
}

// setupHTTPClient 按代理复用连接，没有可用代理时禁止直连。
func (s *Services) setupHTTPClient(cfg config.OutboundConfig) {
	base := http.DefaultTransport.(*http.Transport).Clone()
	base.MaxIdleConns = 100
	base.MaxIdleConnsPerHost = 10
	base.MaxConnsPerHost = 50
	base.ResponseHeaderTimeout = cfg.RequestTimeout
	base.Proxy = func(req *http.Request) (*url.URL, error) {
		proxy, ok := req.Context().Value(proxyKey{}).(*url.URL)
		if !ok {
			return nil, proxypool.ErrNoProxy
		}
		return proxy, nil
	}
	s.httpClient = &http.Client{
		Transport: &proxyTransport{pool: s.proxyPool, base: base, tracer: s.tracer},
		Timeout:   cfg.RequestTimeout,
	}
	s.onClose("关闭 HTTP 客户端异常", func() error {
		base.CloseIdleConnections()
		return nil
	})
}

func (t *proxyTransport) RoundTrip(req *http.Request) (resp *http.Response, err error) {
	ctx := req.Context()
	if t.tracer != nil {
		var span trace.Span
		ctx, span = t.tracer.Start(ctx, req.Method, trace.WithSpanKind(trace.SpanKindClient),
			trace.WithAttributes(attribute.String("http.request.method", req.Method),
				attribute.String("server.address", req.URL.Hostname())))
		defer func() {
			if err != nil {
				// Raw network errors may include the target URL or proxy password.
				span.SetStatus(codes.Error, "outbound request failed")
			} else if resp != nil {
				span.SetAttributes(attribute.Int("http.response.status_code", resp.StatusCode))
				if resp.StatusCode >= 400 {
					span.SetStatus(codes.Error, http.StatusText(resp.StatusCode))
				}
			}
			span.End()
		}()
	}
	if err := req.Context().Err(); err != nil {
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, err
	}
	proxy, err := t.pool.Next()
	if err != nil {
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, err
	}
	out := req.Clone(context.WithValue(ctx, proxyKey{}, proxy))
	if t.tracer != nil {
		if out.Header == nil {
			out.Header = make(http.Header)
		}
		out.Header.Del("Tracestate")
		propagation.TraceContext{}.Inject(ctx, propagation.HeaderCarrier(out.Header))
	}
	resp, err = t.base.RoundTrip(out)
	if err != nil {
		// Attribute only explicit proxy-connection errors to the proxy. Target
		// failures, TLS errors, and cancellation must not poison shared health.
		var op *net.OpError
		if req.Context().Err() == nil && errors.As(err, &op) && op.Op == "proxyconnect" {
			t.pool.ReportFailure(proxy.String())
		}
		return nil, err
	}
	if resp.StatusCode == http.StatusProxyAuthRequired {
		t.pool.ReportFailure(proxy.String())
	} else {
		t.pool.ReportSuccess(proxy.String())
	}
	return resp, nil
}
