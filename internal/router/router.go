// Package router 注册路由及中间件。
package router

import (
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"

	"go.opentelemetry.io/otel/trace"

	"adv/internal/handler"
	"adv/internal/middleware"
	"adv/internal/response"
)

type Handlers struct {
	AccountAdvReports *handler.AccountAdvReport
	Proxies           *handler.Proxy
	AccountInsights   *handler.AccountInsight
	AccountDemands    *handler.AccountDemand
}

func New(logger *slog.Logger, tracer trace.Tracer, adminToken string, handlers Handlers, trustedProxyHops int) http.Handler {
	root := http.NewServeMux()
	api := http.NewServeMux()
	registerRoutes(root, api, handlers)

	// 所有管理接口先鉴权，再匹配版本、路径和请求方法。
	api.HandleFunc("/", handler.NotFound)
	root.Handle("/api/", middleware.RequireAdmin(adminToken, api))

	root.HandleFunc("/", handler.NotFound)
	return middleware.HTTPWithProxyHops(logger, tracer, root, trustedProxyHops)
}

type routeMux interface {
	HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request))
}

func registerRoutes(root, api routeMux, handlers Handlers) {
	root.HandleFunc("GET /healthz", handler.Health)
	registerV1(api, handlers)
}

// Routes 收集实际注册的路由，供文档生成使用，不调用处理器。
func Routes() map[string]http.HandlerFunc {
	routes := routeMap{}
	registerRoutes(routes, routes, Handlers{})
	return routes
}

func Patterns() []string {
	return slices.Sorted(maps.Keys(Routes()))
}

type routeMap map[string]http.HandlerFunc

func (m routeMap) HandleFunc(pattern string, fn func(http.ResponseWriter, *http.Request)) {
	// 不带方法的路径用于返回 405，不是独立接口。
	if strings.Contains(pattern, " ") {
		m[pattern] = fn
	}
}

// 为同一路径注册各方法和 JSON 格式的 405 响应，GET 同时支持 HEAD。
func registerResource(api routeMux, path string, methods map[string]http.HandlerFunc) {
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
