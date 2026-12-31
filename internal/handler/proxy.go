package handler

import (
	"context"
	"errors"
	"net/http"

	"adv/internal/request"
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
	address, err := request.ParseProxyURL(w, r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.proxies.Add(r.Context(), address); err != nil {
		if errors.Is(err, proxypool.ErrInvalidProxy) {
			response.Error(w, http.StatusBadRequest, "代理 URL 无效")
		} else {
			response.Error(w, http.StatusInternalServerError, "添加代理失败")
		}
		return
	}
	response.OK(w, nil)
}

func (h *Proxy) Remove(w http.ResponseWriter, r *http.Request) {
	id, err := request.ParseProxyID(r.PathValue("id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.proxies.Remove(r.Context(), id); err != nil {
		if errors.Is(err, service.ErrProxyNotFound) {
			response.Error(w, http.StatusNotFound, "代理不存在")
		} else {
			response.Error(w, http.StatusInternalServerError, "删除代理失败")
		}
		return
	}
	response.OK(w, nil)
}
