// Package response writes the JSON envelope shared by handlers and middleware.
package response

import (
	"encoding/json"
	"net/http"
)

type body struct {
	Code    string `json:"code"`
	Message string `json:"message,omitempty"`
	Data    any    `json:"data,omitempty"`
}

func OK(w http.ResponseWriter, data any) {
	writeJSON(w, http.StatusOK, body{Code: "ok", Data: data})
}

func Error(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, body{Code: code, Message: message})
}

func writeJSON(w http.ResponseWriter, status int, b body) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(b)
}
