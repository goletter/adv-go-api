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

// @Summary 列出当前进程的代理和冷却状态
// @ID listProxies
// @Tags 代理管理
// @Success 200 {object} response.Body[[]proxypool.Status]
// @Router /api/v1/proxies [get]
func (h *Proxy) List(w http.ResponseWriter, r *http.Request) {
	response.OK(w, h.proxies.List(r.Context()))
}

// @Summary 添加代理
// @Description 请求体最大 16 KiB。重复添加同一地址时保留原有 ID 和健康状态。
// @ID addProxy
// @Tags 代理管理
// @Param body body request.ProxyInput true "代理地址"
// @Success 200 {object} response.Empty
// @Failure 400
// @Router /api/v1/proxies [post]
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

// @Summary 按 ID 删除当前进程中的代理
// @ID removeProxy
// @Tags 代理管理
// @Param id path int true "从当前进程的代理列表获取，重启后需重新查询。" minimum(1) example(1) Format(uint64)
// @Success 200 {object} response.Empty
// @Failure 400,404
// @Router /api/v1/proxies/{id} [delete]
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
