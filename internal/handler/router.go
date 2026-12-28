// Package handler implements HTTP parsing and response formatting.
package handler

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"adv/internal/service"
	"adv/pkg/proxypool"
)

type proxyService interface {
	List() []proxypool.Status
	Add(string) error
	Remove(uint64) error
}

type response struct {
	Code    string `json:"code"`
	Message string `json:"message,omitempty"`
	Data    any    `json:"data,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, body response) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func NewRouter(proxies proxyService, adminToken string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, response{Code: "ok", Data: map[string]string{"status": "ok"}})
	})
	management := http.NewServeMux()
	management.HandleFunc("GET /api/v1/proxies", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, response{Code: "ok", Data: proxies.List()})
	})
	management.HandleFunc("POST /api/v1/proxies", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			URL string `json:"url"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, response{Code: "invalid_request", Message: "请求体必须是包含 url 的 JSON 对象"})
			return
		}
		if err := decoder.Decode(&struct{}{}); err != io.EOF {
			writeJSON(w, http.StatusBadRequest, response{Code: "invalid_request", Message: "请求体只能包含一个 JSON 对象"})
			return
		}
		if err := proxies.Add(body.URL); err != nil {
			if errors.Is(err, proxypool.ErrInvalidProxy) {
				writeJSON(w, http.StatusBadRequest, response{Code: "invalid_proxy", Message: "代理 URL 无效"})
			} else {
				writeJSON(w, http.StatusInternalServerError, response{Code: "internal_error", Message: "添加代理失败"})
			}
			return
		}
		writeJSON(w, http.StatusOK, response{Code: "ok"})
	})
	management.HandleFunc("DELETE /api/v1/proxies/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseUint(r.PathValue("id"), 10, 64)
		if err != nil || id == 0 {
			writeJSON(w, http.StatusBadRequest, response{Code: "invalid_id", Message: "代理 ID 必须是正整数"})
			return
		}
		if err := proxies.Remove(id); err != nil {
			if errors.Is(err, service.ErrProxyNotFound) {
				writeJSON(w, http.StatusNotFound, response{Code: "proxy_not_found", Message: "代理不存在"})
			} else {
				writeJSON(w, http.StatusInternalServerError, response{Code: "internal_error", Message: "删除代理失败"})
			}
			return
		}
		writeJSON(w, http.StatusOK, response{Code: "ok"})
	})
	mux.Handle("/api/", authorize(adminToken, management))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, response{Code: "not_found", Message: "接口不存在"})
	})
	return mux
}

func authorize(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if token == "" {
			writeJSON(w, http.StatusServiceUnavailable, response{Code: "management_disabled", Message: "尚未配置管理令牌"})
			return
		}
		header := r.Header.Get("Authorization")
		credentials, ok := strings.CutPrefix(header, "Bearer ")
		if !ok || subtle.ConstantTimeCompare([]byte(credentials), []byte(token)) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeJSON(w, http.StatusUnauthorized, response{Code: "unauthorized", Message: "管理令牌无效"})
			return
		}
		next.ServeHTTP(w, r)
	})
}
