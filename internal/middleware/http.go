// Package middleware handles HTTP logging, recovery and authorization.
package middleware

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"adv/internal/logging"
	"adv/internal/response"
)

type recorder struct {
	http.ResponseWriter
	status int
}

func (w *recorder) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *recorder) WriteHeader(status int) {
	if status >= 100 && status < 200 {
		w.ResponseWriter.WriteHeader(status)
		return
	}
	if w.status == 0 {
		w.status = status
		w.ResponseWriter.WriteHeader(status)
	}
}

func (w *recorder) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(body)
}

// HTTP logs request metadata only, excluding query strings, bodies, credentials
// and panic values. Request IDs are unique within one server process.
func HTTP(logger *slog.Logger, tracer trace.Tracer, next http.Handler) http.Handler {
	var sequence atomic.Uint64
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		id := strconv.FormatUint(sequence.Add(1), 10)
		w.Header().Set("X-Request-ID", id)
		ctx := logging.WithLogger(r.Context(), logger.With("request_id", id))
		var span trace.Span
		if tracer != nil {
			if len(r.Header.Values("Traceparent")) == 1 {
				ctx = propagation.TraceContext{}.Extract(ctx, propagation.HeaderCarrier(r.Header))
			}
			ctx, span = tracer.Start(ctx, r.Method, trace.WithSpanKind(trace.SpanKindServer),
				trace.WithAttributes(attribute.String("http.request.method", r.Method), attribute.String("request_id", id)))
			w.Header().Set("X-Trace-ID", span.SpanContext().TraceID().String())
		}
		requestLog := logging.FromContext(ctx)
		r = r.WithContext(ctx)
		rw := &recorder{ResponseWriter: w}
		// Run after recovery, even when a partial response has to be aborted.
		defer func() {
			status := rw.status
			if status == 0 {
				status = http.StatusOK
			}
			if span != nil {
				finishRequestSpan(span, r, status)
			}
			level := slog.LevelInfo
			switch {
			case status >= 500:
				level = slog.LevelError
			case status >= 400:
				level = slog.LevelWarn
			}
			requestLog.Log(ctx, level, "http request", "method", r.Method, "path", r.URL.Path, "status", status, "duration", time.Since(start))
		}()
		defer func() {
			if recover() == nil {
				return
			}
			requestLog.ErrorContext(ctx, "request panic")
			if span != nil {
				span.SetStatus(codes.Error, "request panic")
			}
			if rw.status != 0 {
				panic(http.ErrAbortHandler)
			}
			response.Error(rw, http.StatusInternalServerError, "internal_error", "服务内部错误")
		}()
		next.ServeHTTP(rw, r)
	})
}

func finishRequestSpan(span trace.Span, r *http.Request, status int) {
	// ServeMux populates Pattern after matching. Never use a raw URL as a
	// fallback: it may include credentials, query strings or resource IDs.
	route := r.Pattern
	if _, path, ok := strings.Cut(route, " "); ok {
		route = path
	}
	if route != "" {
		span.SetName(r.Method + " " + route)
		span.SetAttributes(attribute.String("http.route", route))
	}
	span.SetAttributes(attribute.Int("http.response.status_code", status))
	if status >= 500 {
		span.SetStatus(codes.Error, http.StatusText(status))
	}
	span.End()
}
