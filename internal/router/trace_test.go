package router

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"adv/internal/handler"
	"adv/internal/service"
	"adv/pkg/proxypool"
)

func TestManagementTrace(t *testing.T) {
	for _, version := range []string{"v1", "v2"} {
		t.Run(version, func(t *testing.T) {
			checkManagementTrace(t, "/api/"+version+"/proxies")
		})
	}
}

func checkManagementTrace(t *testing.T, path string) {
	t.Helper()
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	defer provider.Shutdown(t.Context())
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	pool, _ := proxypool.New(proxypool.Config{})
	router := New(logger, provider.Tracer("test"), "private-token", Handlers{
		Proxies: handler.NewProxy(service.NewProxyService(pool)),
	})
	const traceID = "11112222333344445555666677778888"
	const parent = "1234567890abcdef"
	req := httptest.NewRequest("DELETE", path+"/998877?token=private-query", nil)
	req.Header.Set("Authorization", "Bearer private-token")
	req.Header.Set("Traceparent", "00-"+traceID+"-"+parent+"-01")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != 404 || w.Header().Get("X-Trace-ID") != traceID {
		t.Fatalf("response: %d %v", w.Code, w.Header())
	}
	spans := recorder.Ended()
	if len(spans) != 2 {
		t.Fatalf("got %d spans, want a service span and a server span", len(spans))
	}
	child, server := spans[0], spans[1]
	if server.Name() != "DELETE "+path+"/{id}" || server.SpanKind() != trace.SpanKindServer ||
		!server.Parent().IsRemote() || server.Parent().SpanID().String() != parent {
		t.Fatalf("unexpected server span: %q, parent %v", server.Name(), server.Parent())
	}
	if child.Name() != "proxy.remove" || child.Parent().SpanID() != server.SpanContext().SpanID() ||
		child.SpanContext().TraceID().String() != traceID {
		t.Fatal("proxy operation is not a child of the server span")
	}
	var record map[string]any
	if err := json.Unmarshal(logs.Bytes(), &record); err != nil {
		t.Fatal(err)
	}
	if record["trace_id"] != traceID || record["span_id"] != server.SpanContext().SpanID().String() ||
		record["request_id"] != w.Header().Get("X-Request-ID") {
		t.Fatal("response, access log and span IDs differ")
	}
	for _, span := range spans {
		data := fmt.Sprint(span.Name(), span.Attributes(), span.Events(), span.Status())
		if strings.Contains(data, "private-") || strings.Contains(data, "998877") {
			t.Fatalf("sensitive or high-cardinality span data: %s", data)
		}
	}
}
