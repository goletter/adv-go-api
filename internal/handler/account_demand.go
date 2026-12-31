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

// @Summary 账户需求分页列表
// @Description 按 ID 倒序，支持组合精确筛选。字符串为空时忽略，参数不能重复。
// @ID listAccountDemands
// @Tags 账户需求
// @Param page query int false "页码" minimum(1) default(1)
// @Param page_size query int false "每页条数" minimum(1) maximum(100) default(20)
// @Param filter query model.AccountDemandFilter false "精确筛选"
// @Success 200 {object} response.Body[service.AccountDemandPage]
// @Failure 400
// @Router /api/v1/account-demands [get]
func (h *AccountDemand) List(w http.ResponseWriter, r *http.Request) {
	query, err := request.ParseAccountDemandQuery(r.URL.RawQuery)
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	page, err := h.demands.List(r.Context(), query)
	writeDemandResult(w, page, err)
}

// @Summary 按 ID 查看账户需求详情
// @ID getAccountDemand
// @Tags 账户需求
// @Param id path int true "账户需求记录 ID。" minimum(1) example(42) Format(uint64)
// @Success 200 {object} response.Body[model.AccountDemand]
// @Failure 400,404
// @Router /api/v1/account-demands/{id} [get]
func (h *AccountDemand) Detail(w http.ResponseWriter, r *http.Request) {
	id, err := request.ParseAccountDemandID(r.PathValue("id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	row, err := h.demands.Detail(r.Context(), id)
	writeDemandResult(w, row, err)
}

// @Summary 新增账户需求
// @Description 写入需求表，接口本身不调用广告平台。请求体最大 16 KiB。
// @ID createAccountDemand
// @Tags 账户需求
// @Param body body model.AccountDemand true "新增需求，必须提供 order_no、code 和 type。"
// @Success 200 {object} response.Body[model.AccountDemand]
// @Failure 400,409
// @Router /api/v1/account-demands [post]
func (h *AccountDemand) Create(w http.ResponseWriter, r *http.Request) {
	input, err := request.ParseAccountDemand(w, r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	row, err := h.demands.Create(r.Context(), input)
	writeDemandResult(w, row, err)
}

// @Summary 修改账户需求
// @ID updateAccountDemand
// @Tags 账户需求
// @Param id path int true "账户需求记录 ID。" minimum(1) example(42) Format(uint64)
// @Param body body model.AccountDemand true "至少传一项，未传字段保持原值，最大 16 KiB。"
// @Success 200 {object} response.Body[model.AccountDemand]
// @Failure 400,404,409
// @Router /api/v1/account-demands/{id} [put]
// @Router /api/v1/account-demands/{id} [patch]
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

// @Summary 按 ID 永久删除一条账户需求
// @ID deleteAccountDemand
// @Tags 账户需求
// @Param id path int true "账户需求记录 ID。" minimum(1) example(42) Format(uint64)
// @Success 200 {object} response.Empty
// @Failure 400,404
// @Router /api/v1/account-demands/{id} [delete]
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
