// Package outbound provides the shared HTTP client for business services.
package outbound

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"time"

	"adv/pkg/proxypool"
)

type proxyKey struct{}

type transport struct {
	pool *proxypool.Pool
	base *http.Transport
}

// New returns a reusable client and its idle-connection cleanup function.
// Transport partitions pooled connections by proxy automatically. No direct
// fallback or application-level retries are performed.
func New(pool *proxypool.Pool, timeout time.Duration) (*http.Client, func()) {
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
	return &http.Client{Transport: &transport{pool: pool, base: base}, Timeout: timeout}, base.CloseIdleConnections
}

func (t *transport) RoundTrip(req *http.Request) (*http.Response, error) {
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
	ctx := context.WithValue(req.Context(), proxyKey{}, proxy)
	resp, err := t.base.RoundTrip(req.Clone(ctx))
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
