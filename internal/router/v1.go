package router

import "net/http"

func registerV1(api *http.ServeMux, h Handlers) {
	api.HandleFunc("GET /api/v1/proxies", h.Proxies.List)
	api.HandleFunc("POST /api/v1/proxies", h.Proxies.Add)
	api.HandleFunc("DELETE /api/v1/proxies/{id}", h.Proxies.Remove)
}
