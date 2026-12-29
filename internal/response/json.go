// Package response writes the JSON envelope shared by handlers and middleware.
package response

import (
	"encoding/json"
	"net/http"
)

const TraceIDHeader = "X-Trace-ID"

type body struct {
	Code    int    `json:"code"`
	Data    any    `json:"data"`
	Message string `json:"message"`
	TraceID string `json:"trace_id"`
}

func OK(w http.ResponseWriter, data any) {
	writeJSON(w, body{Code: http.StatusOK, Data: data})
}

func Error(w http.ResponseWriter, status int, message string) {
	writeJSON(w, body{Code: status, Message: message})
}

func writeJSON(w http.ResponseWriter, b body) {
	b.TraceID = w.Header().Get(TraceIDHeader)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(b.Code)
	_ = json.NewEncoder(w).Encode(b)
}
