package handler

import (
	"errors"
	"net/http"

	"adv/internal/model"
	"adv/internal/request"
	"adv/internal/response"
	"adv/internal/service"
)

type AccountDemand struct {
	demands *service.AccountDemandService
}

func NewAccountDemand(demands *service.AccountDemandService) *AccountDemand {
	return &AccountDemand{demands: demands}
}

func (h *AccountDemand) List(w http.ResponseWriter, r *http.Request) {
	query, err := request.ParseAccountDemandQuery(r.URL.RawQuery)
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	page, err := h.demands.List(r.Context(), query)
	writeDemandResult(w, page, err)
}

func (h *AccountDemand) Detail(w http.ResponseWriter, r *http.Request) {
	id, err := request.ParseAccountDemandID(r.PathValue("id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	row, err := h.demands.Detail(r.Context(), id)
	writeDemandResult(w, row, err)
}

func (h *AccountDemand) Create(w http.ResponseWriter, r *http.Request) {
	input, err := request.ParseAccountDemand(w, r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	row, err := h.demands.Create(r.Context(), input)
	writeDemandResult(w, row, err)
}

func (h *AccountDemand) Update(w http.ResponseWriter, r *http.Request) {
	id, err := request.ParseAccountDemandID(r.PathValue("id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	input, err := request.ParseAccountDemand(w, r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	row, err := h.demands.Update(r.Context(), id, input)
	writeDemandResult(w, row, err)
}

func (h *AccountDemand) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := request.ParseAccountDemandID(r.PathValue("id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	writeDemandResult(w, nil, h.demands.Delete(r.Context(), id))
}

func writeDemandResult(w http.ResponseWriter, data any, err error) {
	switch {
	case err == nil:
		response.OK(w, data)
	case errors.Is(err, service.ErrDatabaseDisabled):
		response.Error(w, http.StatusServiceUnavailable, "MySQL 未启用")
	case errors.Is(err, service.ErrAccountDemandNotFound):
		response.Error(w, http.StatusNotFound, "账户需求不存在")
	case errors.Is(err, model.ErrDuplicateOrderNo):
		response.Error(w, http.StatusConflict, "需求单号已存在")
	default:
		response.Error(w, http.StatusInternalServerError, "账户需求操作失败")
	}
}
