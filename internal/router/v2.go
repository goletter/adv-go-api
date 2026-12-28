package router

import "net/http"

func registerV2(api *http.ServeMux, h Handlers) {
	api.HandleFunc("GET /api/v2/proxies", h.Proxies.List)
	api.HandleFunc("POST /api/v2/proxies", h.Proxies.Add)
	api.HandleFunc("DELETE /api/v2/proxies/{id}", h.Proxies.Remove)
}
