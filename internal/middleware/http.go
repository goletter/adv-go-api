// Package middleware 负责请求日志、链路追踪、异常恢复和鉴权。
package middleware

import (
	"log/slog"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/trace"

	"adv/internal/logging"
	"adv/internal/response"
)

// HTTP 为每次请求分配 ID，关联访问日志和追踪信息。
func HTTP(logger *slog.Logger, tracer trace.Tracer, next http.Handler) http.Handler {
	return HTTPWithProxyHops(logger, tracer, next, 0)
}

// HTTPWithProxyHops 仅在入口经过固定数量的可信反向代理时使用转发头。
func HTTPWithProxyHops(logger *slog.Logger, tracer trace.Tracer, next http.Handler, trustedProxyHops int) http.Handler {
	var sequence atomic.Uint64
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		access := accessLog{start: time.Now(), rawQuery: r.URL.RawQuery}
		clientIP, peerIP, scheme := requestSource(r, trustedProxyHops)
		access.peerIP, access.scheme = peerIP, scheme
		rw := &recorder{ResponseWriter: w}
		id := strconv.FormatUint(sequence.Add(1), 10)
		w.Header().Set("X-Request-ID", id)
		requestLog := logger.With("request_id", id, "client_ip", clientIP,
			"user_agent_original", logHeader(r.UserAgent()))
		ctx := logging.WithLogger(r.Context(), requestLog)
		var span trace.Span

		// defer 逆序执行，先恢复异常，再按最终结果记录追踪信息和访问日志。
		defer func() {
			if span != nil {
				finishRequestSpan(span, r, rw.statusCode(), rw.aborted)
			}
			access.write(requestLog, r, rw)
		}()
		defer func() {
			if cause := recover(); cause != nil {
				rw.handlePanic(r, requestLog, cause)
			}
		}()

		if tracer != nil {
			ctx, span = startRequestSpan(ctx, tracer, r, id)
			w.Header().Set(response.TraceIDHeader, span.SpanContext().TraceID().String())
		}
		requestLog = logging.FromContext(ctx)
		r = r.WithContext(ctx)
		if r.Body != nil && r.Body != http.NoBody {
			r.Body = access.input.capture(r.Body)
		}
		next.ServeHTTP(rw, r)
	})
}

func (w *recorder) handlePanic(r *http.Request, logger *slog.Logger, cause any) {
	// ErrAbortHandler 是 net/http 主动中断请求的信号。
	if cause != http.ErrAbortHandler {
		logger.ErrorContext(r.Context(), "request panic",
			"method", r.Method, "route", routePattern(r), logging.PanicDetails(cause))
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
