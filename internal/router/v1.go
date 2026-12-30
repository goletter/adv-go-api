package router

import "net/http"

func registerV1(api *http.ServeMux, h Handlers) {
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
	registerResource(api, "/api/v1/account-insights", map[string]http.HandlerFunc{
		http.MethodGet: h.AccountInsights.List,
	})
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
