// Package middleware implements shared HTTP request logging and recovery.
package middleware

import (
	"log/slog"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"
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
func HTTP(logger *slog.Logger, next http.Handler) http.Handler {
	var sequence atomic.Uint64
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		id := strconv.FormatUint(sequence.Add(1), 10)
		w.Header().Set("X-Request-ID", id)
		rw := &recorder{ResponseWriter: w}
		defer func() {
			if recovered := recover(); recovered != nil {
				logger.Error("request panic", "request_id", id)
				if rw.status == 0 {
					rw.Header().Set("Content-Type", "application/json; charset=utf-8")
					rw.WriteHeader(http.StatusInternalServerError)
					_, _ = rw.Write([]byte("{\"code\":\"internal_error\",\"message\":\"服务内部错误\"}\n"))
				} else {
					panic(http.ErrAbortHandler)
				}
			}
			status := rw.status
			if status == 0 {
				status = http.StatusOK
			}
			logger.Info("http request", "request_id", id, "method", r.Method, "path", r.URL.Path, "status", status, "duration", time.Since(start))
		}()
		next.ServeHTTP(rw, r)
	})
}
