package middleware

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"adv/internal/logging"
)

func TestTraceRecoveryAndSampling(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	defer provider.Shutdown(t.Context())
	var output bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&output, nil))
	h := HTTP(logger, provider.Tracer("test"), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		logging.FromContext(r.Context()).Info("business")
		panic("private-panic")
	}))
	const upstreamID = "11112222333344445555666677778888"
	for _, parent := range []string{"", "invalid", "00-" + upstreamID + "-1234567890abcdef-00"} {
		output.Reset()
		recorder.Reset()
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/test?token=private-query", nil)
		r.Header.Set("Traceparent", parent)
		h.ServeHTTP(w, r)
		id := w.Header().Get("X-Trace-ID")
		if _, err := trace.TraceIDFromHex(id); err != nil || w.Code != 500 {
			t.Fatalf("request did not return a valid trace ID and 500: %q, %d", id, w.Code)
		}
		records := bytes.Split(bytes.TrimSpace(output.Bytes()), []byte("\n"))
		if len(records) != 3 || strings.Contains(output.String(), "private-") {
			t.Fatal("unexpected log count or leaked private data")
		}
		for i, line := range records {
			var record struct {
				TraceID string `json:"trace_id"`
				Output  struct {
					TraceID string `json:"trace_id"`
					Code    int    `json:"code"`
				} `json:"output"`
			}
			if err := json.Unmarshal(line, &record); err != nil || record.TraceID != id {
				t.Fatalf("log %d missing request trace ID", i)
			}
			if i == 2 && (record.Output.TraceID != id || record.Output.Code != 500) {
				t.Fatal("access log missing recovered error response")
			}
		}
		spans := recorder.Ended()
		if strings.HasSuffix(parent, "-00") {
			if id != upstreamID || len(spans) != 0 {
				t.Fatal("upstream decision not respected")
			}
			continue
		}
		if len(spans) != 1 || spans[0].Parent().IsValid() || spans[0].Status().Code != codes.Error {
			t.Fatal("expected one failed root span")
		}
		if strings.Contains(fmt.Sprint(spans[0].Events(), spans[0].Attributes(), spans[0].Status()), "private-") {
			t.Fatal("panic or query was captured on the span")
		}
	}
}
