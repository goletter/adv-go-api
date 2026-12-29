package router

import "net/http"

func registerV2(api *http.ServeMux, h Handlers) {
	registerResource(api, "/api/v2/proxies", map[string]http.HandlerFunc{
		http.MethodGet:  h.Proxies.List,
		http.MethodPost: h.Proxies.Add,
	})
	registerResource(api, "/api/v2/proxies/{id}", map[string]http.HandlerFunc{
		http.MethodDelete: h.Proxies.Remove,
	})
}
