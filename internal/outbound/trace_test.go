package outbound

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"adv/pkg/proxypool"
)

func TestOutboundTrace(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	defer provider.Shutdown(t.Context())
	tracer := provider.Tracer("test")
	pool, err := proxypool.New(proxypool.Config{Proxies: []string{"http://user:private-password@proxy.invalid:80"}})
	if err != nil {
		t.Fatal(err)
	}
	client, closeClient := New(pool, 3*time.Second, tracer)
	defer closeClient()
	headers := make(chan http.Header, 1)
	client.Transport.(*transport).base.DialContext = func(context.Context, string, string) (net.Conn, error) {
		c, s := net.Pipe()
		go func() {
			defer s.Close()
			_ = s.SetDeadline(time.Now().Add(3 * time.Second))
			req, err := http.ReadRequest(bufio.NewReader(s))
			if err != nil {
				return
			}
			headers <- req.Header
			_, _ = io.WriteString(s, "HTTP/1.1 503 Unavailable\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
		}()
		return c, nil
	}
	prop := propagation.TraceContext{}
	ctx := prop.Extract(t.Context(), propagation.MapCarrier{
		"traceparent": "00-11112222333344445555666677778888-1234567890abcdef-01",
		"tracestate":  "vendor=test",
	})
	ctx, parent := tracer.Start(ctx, "business")
	defer parent.End()
	req, _ := http.NewRequestWithContext(ctx, "GET", "http://target.invalid/private-path?token=private-query", nil)
	req.Header.Set("Traceparent", "stale")
	req.Header.Set("Tracestate", "old=value")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if req.Header.Get("Traceparent") != "stale" || req.Header.Get("Tracestate") != "old=value" {
		t.Fatal("original headers changed")
	}
	spans := recorder.Ended()
	if len(spans) != 1 || spans[0].SpanKind() != trace.SpanKindClient || spans[0].Status().Code != codes.Error {
		t.Fatal("missing failed client span")
	}
	span := spans[0]
	remote := trace.SpanContextFromContext(prop.Extract(t.Context(), propagation.HeaderCarrier(<-headers)))
	if span.Parent().SpanID() != parent.SpanContext().SpanID() || remote.TraceID() != parent.SpanContext().TraceID() ||
		remote.SpanID() != span.SpanContext().SpanID() || remote.TraceState().String() != "vendor=test" {
		t.Fatal("trace context not propagated through proxy")
	}
	if strings.Contains(fmt.Sprint(span.Name(), span.Attributes(), span.Events(), span.Status()), "private-") {
		t.Fatal("outbound span included a password, path or query")
	}
}
