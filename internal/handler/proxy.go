package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"adv/internal/response"
	"adv/internal/service"
	"adv/pkg/proxypool"
)

type proxyService interface {
	List(context.Context) []proxypool.Status
	Add(context.Context, string) error
	Remove(context.Context, uint64) error
}

type Proxy struct {
	proxies proxyService
}

func NewProxy(proxies proxyService) *Proxy {
	return &Proxy{proxies: proxies}
}

func (h *Proxy) List(w http.ResponseWriter, r *http.Request) {
	response.OK(w, h.proxies.List(r.Context()))
}

func (h *Proxy) Add(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL string `json:"url"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid_request", "请求体必须是包含 url 的 JSON 对象")
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		response.Error(w, http.StatusBadRequest, "invalid_request", "请求体只能包含一个 JSON 对象")
		return
	}
	if err := h.proxies.Add(r.Context(), body.URL); err != nil {
		if errors.Is(err, proxypool.ErrInvalidProxy) {
			response.Error(w, http.StatusBadRequest, "invalid_proxy", "代理 URL 无效")
		} else {
			response.Error(w, http.StatusInternalServerError, "internal_error", "添加代理失败")
		}
		return
	}
	response.OK(w, nil)
}

func (h *Proxy) Remove(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseUint(r.PathValue("id"), 10, 64)
	if err != nil || id == 0 {
		response.Error(w, http.StatusBadRequest, "invalid_id", "代理 ID 必须是正整数")
		return
	}
	if err := h.proxies.Remove(r.Context(), id); err != nil {
		if errors.Is(err, service.ErrProxyNotFound) {
			response.Error(w, http.StatusNotFound, "proxy_not_found", "代理不存在")
		} else {
			response.Error(w, http.StatusInternalServerError, "internal_error", "删除代理失败")
		}
		return
	}
	response.OK(w, nil)
}
