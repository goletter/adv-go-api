// Package outbound provides the shared HTTP client for business services.
package outbound

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"adv/pkg/proxypool"
)

type proxyKey struct{}

type transport struct {
	pool   *proxypool.Pool
	base   *http.Transport
	tracer trace.Tracer
}

// New returns a reusable client and its idle-connection cleanup function.
// Transport partitions pooled connections by proxy automatically. No direct
// fallback or application-level retries are performed.
func New(pool *proxypool.Pool, timeout time.Duration, tracer trace.Tracer) (*http.Client, func()) {
	base := http.DefaultTransport.(*http.Transport).Clone()
	base.MaxIdleConns = 100
	base.MaxIdleConnsPerHost = 10
	base.MaxConnsPerHost = 50
	base.ResponseHeaderTimeout = timeout
	base.Proxy = func(req *http.Request) (*url.URL, error) {
		proxy, ok := req.Context().Value(proxyKey{}).(*url.URL)
		if !ok {
			return nil, proxypool.ErrNoProxy
		}
		return proxy, nil
	}
	return &http.Client{Transport: &transport{pool: pool, base: base, tracer: tracer}, Timeout: timeout}, base.CloseIdleConnections
}

func (t *transport) RoundTrip(req *http.Request) (resp *http.Response, err error) {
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
