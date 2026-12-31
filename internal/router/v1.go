package router

import "net/http"

func registerV1(api routeMux, h Handlers) {
	registerResource(api, "/api/v1/account-demands", map[string]http.HandlerFunc{
		http.MethodGet:  h.AccountDemands.List,
		http.MethodPost: h.AccountDemands.Create,
	})
	registerResource(api, "/api/v1/account-demands/{id}", map[string]http.HandlerFunc{
		http.MethodGet:    h.AccountDemands.Detail,
		http.MethodPut:    h.AccountDemands.Update,
		http.MethodPatch:  h.AccountDemands.Update,
		http.MethodDelete: h.AccountDemands.Delete,
	})
	registerResource(api, "/api/v1/account-adv-reports", map[string]http.HandlerFunc{
		http.MethodGet: h.AccountAdvReports.List,
	})
	registerResource(api, "/api/v1/account-adv-reports/export", map[string]http.HandlerFunc{
		http.MethodGet: h.AccountAdvReports.Export,
	})
	registerResource(api, "/api/v1/account-insights", map[string]http.HandlerFunc{
		http.MethodGet: h.AccountInsights.List,
	})
	// export 与 {id} 同为只读，共用下方的 405 处理，避免无方法的静态路径与 GET {id} 冲突。
	api.HandleFunc("GET /api/v1/account-insights/export", h.AccountInsights.Export)
	registerResource(api, "/api/v1/account-insights/{id}", map[string]http.HandlerFunc{
		http.MethodGet: h.AccountInsights.Detail,
	})
	registerResource(api, "/api/v1/proxies", map[string]http.HandlerFunc{
		http.MethodGet:  h.Proxies.List,
		http.MethodPost: h.Proxies.Add,
	})
	registerResource(api, "/api/v1/proxies/{id}", map[string]http.HandlerFunc{
		http.MethodDelete: h.Proxies.Remove,
	})
}
