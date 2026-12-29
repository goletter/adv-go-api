// Package router assembles the HTTP routes and their middleware.
package router

import (
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"go.opentelemetry.io/otel/trace"

	"adv/internal/handler"
	"adv/internal/middleware"
	"adv/internal/response"
)

type Handlers struct {
	Proxies         *handler.Proxy
	AccountInsights *handler.AccountInsight
}

func New(logger *slog.Logger, tracer trace.Tracer, adminToken string, handlers Handlers) http.Handler {
	root := http.NewServeMux()
	root.HandleFunc("GET /healthz", handler.Health)

	// Authenticate the entire API before matching versions, paths or methods.
	api := http.NewServeMux()
	registerV1(api, handlers)
	// registerV2(api, handlers)
	api.HandleFunc("/", handler.NotFound)
	root.Handle("/api/", middleware.RequireAdmin(adminToken, api))

	root.HandleFunc("/", handler.NotFound)
	return middleware.HTTP(logger, tracer, root)
}

// 为同一路径注册各方法和 JSON 格式的 405 响应，GET 同时支持 HEAD。
func registerResource(api *http.ServeMux, path string, methods map[string]http.HandlerFunc) {
	allowed := make([]string, 0, len(methods)+1)
	for method, handle := range methods {
		api.HandleFunc(method+" "+path, handle)
		allowed = append(allowed, method)
	}
	if methods[http.MethodGet] != nil && methods[http.MethodHead] == nil {
		allowed = append(allowed, http.MethodHead)
	}
	slices.Sort(allowed)
	allow := strings.Join(allowed, ", ")
	api.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Allow", allow)
		response.Error(w, http.StatusMethodNotAllowed, "请求方法不支持")
	})
}
