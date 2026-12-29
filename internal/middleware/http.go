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
	"adv/internal/recovery"
	"adv/internal/response"
)

type recorder struct {
	http.ResponseWriter
	status  int
	output  logBody
	aborted bool
}

func (w *recorder) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Flush 也会提交响应头。记录隐式的 200，避免后续异常追加错误响应。
func (w *recorder) FlushError() error {
	err := http.NewResponseController(w.ResponseWriter).Flush()
	if err == nil && w.status == 0 {
		w.status = http.StatusOK
	}
	return err
}

func (w *recorder) WriteHeader(status int) {
	if status >= 100 && status < 200 && status != http.StatusSwitchingProtocols {
		w.ResponseWriter.WriteHeader(status)
		return
	}
	if w.status == 0 {
		w.ResponseWriter.WriteHeader(status)
		w.status = status
	}
}

func (w *recorder) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	n, err := w.ResponseWriter.Write(body)
	w.output.Write(body[:n])
	return n, err
}

func (w *recorder) handlePanic(r *http.Request, logger *slog.Logger, cause any) {
	// ErrAbortHandler 是 net/http 主动中断请求的信号。
	if cause != http.ErrAbortHandler {
		logger.ErrorContext(r.Context(), "request panic",
			"method", r.Method, "route", r.Pattern, recovery.Details(cause))
	}
	if cause == http.ErrAbortHandler || w.status != 0 {
		w.aborted = true
		panic(http.ErrAbortHandler)
	}

	// 原响应尚未发送，移除不适用于 JSON 错误响应的实体头。
	w.Header().Del("Content-Length")
	w.Header().Del("Content-Encoding")
	response.Error(w, http.StatusInternalServerError, "服务内部错误")
}

// HTTP correlates the sanitized request and response in one access log entry.
func HTTP(logger *slog.Logger, tracer trace.Tracer, next http.Handler) http.Handler {
	var sequence atomic.Uint64
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		id := strconv.FormatUint(sequence.Add(1), 10)
		w.Header().Set("X-Request-ID", id)
		requestLog := logger.With("request_id", id)
		ctx := logging.WithLogger(r.Context(), requestLog)
		var span trace.Span
		rawQuery := r.URL.RawQuery
		var input logBody
		rw := &recorder{ResponseWriter: w}

		// 先恢复异常，再按实际响应记录访问日志和追踪信息。
		defer func() {
			status := rw.status
			if status == 0 && !rw.aborted {
				status = http.StatusOK
			}
			if span != nil {
				finishRequestSpan(span, r, status, rw.aborted)
			}
			level := slog.LevelInfo
			switch {
			case rw.aborted || status >= 500:
				level = slog.LevelError
			case status >= 400:
				level = slog.LevelWarn
			}
			if requestLog.Enabled(ctx, level) {
				if rw.aborted {
					requestLog = requestLog.With("aborted", true)
				}
				requestLog.Log(ctx, level, "http request",
					"method", r.Method, "path", r.URL.Path, "status", status, "duration", time.Since(start),
					"input", logInput(rawQuery, &input), "output", rw.output.value())
			}
		}()
		defer func() {
			if cause := recover(); cause != nil {
				rw.handlePanic(r, requestLog, cause)
			}
		}()

		if tracer != nil {
			if len(r.Header.Values("Traceparent")) == 1 {
				ctx = propagation.TraceContext{}.Extract(ctx, propagation.HeaderCarrier(r.Header))
			}
			ctx, span = tracer.Start(ctx, r.Method, trace.WithSpanKind(trace.SpanKindServer),
				trace.WithAttributes(attribute.String("http.request.method", r.Method), attribute.String("request_id", id)))
			w.Header().Set(response.TraceIDHeader, span.SpanContext().TraceID().String())
		}
		requestLog = logging.FromContext(ctx)
		r = r.WithContext(ctx)
		if r.Body != nil && r.Body != http.NoBody {
			r.Body = input.capture(r.Body)
		}
		next.ServeHTTP(rw, r)
	})
}

func finishRequestSpan(span trace.Span, r *http.Request, status int, aborted bool) {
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
	if status != 0 {
		span.SetAttributes(attribute.Int("http.response.status_code", status))
	}
	if aborted {
		span.SetStatus(codes.Error, "request aborted")
	} else if status >= 500 {
		span.SetStatus(codes.Error, http.StatusText(status))
	}
	span.End()
}
