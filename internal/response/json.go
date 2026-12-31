// Package response writes the JSON envelope shared by handlers and middleware.
package response

import (
	"encoding/json"
	"net/http"
)

const TraceIDHeader = "X-Trace-ID"

// Body 是统一响应。Swaggo 通过类型参数识别每个接口的 data 结构。
type Body[T any] struct {
	Code    int    `json:"code"` // 与 HTTP 状态码一致
	Data    T      `json:"data"`
	Message string `json:"message"`
	TraceID string `json:"trace_id" pattern:"^([0-9a-f]{32})?$" example:"11112222333344445555666677778888"` // 与 X-Trace-ID 一致，关闭追踪时为空字符串。
}

// Empty 表示 data 固定为 null 的成功或错误响应。
type Empty = Body[any]

func OK(w http.ResponseWriter, data any) {
	writeJSON(w, Body[any]{Code: http.StatusOK, Data: data})
}

func Error(w http.ResponseWriter, status int, message string) {
	writeJSON(w, Empty{Code: status, Message: message})
}

func writeJSON(w http.ResponseWriter, b Body[any]) {
	b.TraceID = w.Header().Get(TraceIDHeader)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(b.Code)
	_ = json.NewEncoder(w).Encode(b)
}
