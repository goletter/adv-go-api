package middleware

import (
	"log/slog"
	"net/http"
	"time"
)

type accessLog struct {
	start    time.Time
	rawQuery string
	peerIP   string
	scheme   string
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
	duration := time.Since(a.start)
	logger.Log(r.Context(), level, "http request",
		"peer_ip", a.peerIP, "scheme", a.scheme, "host", logHeader(r.Host),
		"http_version", r.Proto, "referer_origin", refererOrigin(r.Referer()),
		"method", r.Method, "path", r.URL.Path, "route", routePattern(r), "status", status,
		"duration", duration, "duration_ms", float64(duration)/float64(time.Millisecond),
		"request_body_bytes", a.input.size, "response_body_bytes", rw.output.size,
		"input", logInput(a.rawQuery, &a.input), "output", rw.output.value())
}
