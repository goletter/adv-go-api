// Package router assembles the HTTP routes and their middleware.
package router

import (
	"log/slog"
	"net/http"

	"go.opentelemetry.io/otel/trace"

	"adv/internal/handler"
	"adv/internal/middleware"
)

type Handlers struct {
	Proxies *handler.Proxy
}

func New(logger *slog.Logger, tracer trace.Tracer, adminToken string, handlers Handlers) http.Handler {
	root := http.NewServeMux()
	root.HandleFunc("GET /healthz", handler.Health)

	// Authenticate the entire API before matching versions, paths or methods.
	api := http.NewServeMux()
	registerV1(api, handlers)
	registerV2(api, handlers)
	root.Handle("/api/", middleware.RequireAdmin(adminToken, api))

	root.HandleFunc("/", handler.NotFound)
	return middleware.HTTP(logger, tracer, root)
}
