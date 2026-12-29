package middleware

import (
	"log/slog"
	"net/http"
	"time"
)

type accessLog struct {
	start    time.Time
	rawQuery string
	input    logBody
}

func (a *accessLog) write(logger *slog.Logger, r *http.Request, rw *recorder) {
	status := rw.statusCode()
	level := slog.LevelInfo
	switch {
	case rw.aborted || status >= 500:
		level = slog.LevelError
	case status >= 400:
		level = slog.LevelWarn
	}
	if !logger.Enabled(r.Context(), level) {
		return
	}
	if rw.aborted {
		logger = logger.With("aborted", true)
	}
	logger.Log(r.Context(), level, "http request",
		"method", r.Method, "path", r.URL.Path, "status", status, "duration", time.Since(a.start),
		"input", logInput(a.rawQuery, &a.input), "output", rw.output.value())
}
