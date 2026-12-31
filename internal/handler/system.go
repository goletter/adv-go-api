// Package handler 调用业务服务，将结果转换为统一的 HTTP 响应。
package handler

import (
	"net/http"

	"adv/internal/response"
)

type HealthStatus struct {
	Status string `json:"status" enums:"ok" example:"ok"`
}

// @Summary 检查 HTTP 服务
// @Description 不查询数据库，不检查代理端点。
// @ID getHealth
// @Tags 系统
// @Success 200 {object} response.Body[HealthStatus]
// @Router /healthz [get]
func Health(w http.ResponseWriter, _ *http.Request) {
	response.OK(w, HealthStatus{Status: "ok"})
}

func NotFound(w http.ResponseWriter, _ *http.Request) {
	response.Error(w, http.StatusNotFound, "接口不存在")
}
