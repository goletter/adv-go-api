// Package handler 调用业务服务，将结果转换为统一的 HTTP 响应。
package handler

import (
	"net/http"

	"adv/internal/response"
)

func Health(w http.ResponseWriter, _ *http.Request) {
	response.OK(w, map[string]string{"status": "ok"})
}

func NotFound(w http.ResponseWriter, _ *http.Request) {
	response.Error(w, http.StatusNotFound, "接口不存在")
}
