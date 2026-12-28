package tracing

import (
	"testing"

	"go.opentelemetry.io/otel/propagation"

	"adv/internal/config"
)

func TestLocalTracing(t *testing.T) {
	cfg := config.TraceConfig{Enabled: true, ServiceName: "adv-test", SampleRatio: 0}
	tracer, shutdown, err := New(cfg, "test")
	if err != nil {
		t.Fatal(err)
	}
	defer shutdown(t.Context())
	_, root := tracer.Start(t.Context(), "root")
	root.End()
	if !root.SpanContext().IsValid() || root.SpanContext().IsSampled() {
		t.Fatal("zero sampling should retain IDs without sampling new traces")
	}
	ctx := propagation.TraceContext{}.Extract(t.Context(), propagation.MapCarrier{
		"traceparent": "00-11112222333344445555666677778888-1234567890abcdef-01",
	})
	_, child := tracer.Start(ctx, "child")
	child.End()
	if !child.SpanContext().IsSampled() {
		t.Fatal("upstream sample decision was overridden")
	}
}

func TestDisabled(t *testing.T) {
	tracer, shutdown, err := New(config.TraceConfig{Enabled: false}, "test")
	if err != nil || tracer != nil {
		t.Fatalf("disabled tracing should not create a tracer: %v", err)
	}
	if err := shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
}
