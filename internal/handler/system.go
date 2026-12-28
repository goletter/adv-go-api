// Package handler translates HTTP requests into service calls and responses.
package handler

import (
	"net/http"

	"adv/internal/response"
)

func Health(w http.ResponseWriter, _ *http.Request) {
	response.OK(w, map[string]string{"status": "ok"})
}

func NotFound(w http.ResponseWriter, _ *http.Request) {
	response.Error(w, http.StatusNotFound, "not_found", "接口不存在")
}
