package handler

import (
	"context"
	"errors"
	"net/http"

	"adv/internal/model"
	"adv/internal/request"
	"adv/internal/response"
	"adv/internal/service"
)

type accountInsightService interface {
	Detail(context.Context, uint64) (*model.AccountInsight, error)
	List(context.Context, service.AccountInsightQuery) ([]model.AccountInsight, error)
	ListPage(context.Context, service.AccountInsightQuery) (service.AccountInsightPage, error)
}

type AccountInsight struct {
	insights accountInsightService
}

func NewAccountInsight(insights accountInsightService) *AccountInsight {
	return &AccountInsight{insights: insights}
}

// @Summary 查询单条账户报表详情
// @ID getAccountInsight
// @Tags 账户报表
// @Param id path int true "账户报表列表返回的记录 ID。" minimum(1) example(100) Format(uint64)
// @Success 200 {object} response.Body[model.AccountInsight]
// @Failure 400,404
// @Router /api/v1/account-insights/{id} [get]
func (h *AccountInsight) Detail(w http.ResponseWriter, r *http.Request) {
	id, err := request.ParseAccountInsightID(r.PathValue("id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	row, err := h.insights.Detail(r.Context(), id)
	if err != nil {
		writeAccountInsightError(w, err)
		return
	}
	response.OK(w, row)
}

// @Summary 按记录 ID 倒序查询账户报表
// @Description 默认按页码返回对象。仅使用 limit 或 before_id 进行分页时返回数组。
// @Description page 与 limit 同传时仍返回对象。每个参数最多出现一次，不接受未知参数。
// @ID listAccountInsights
// @Tags 账户报表
// @Param code query string false "保留前导零，省略或为空时查询所有账户。" maxLength(100) example(001)
// @Param page query int false "页码模式从第 1 页开始。不能与 before_id 同传。" minimum(1)
// @Param page_size query int false "页码模式每页条数，默认 20。不能与 limit 或 before_id 同传。" minimum(1) maximum(100)
// @Param before_id query int false "游标上界，不包含该记录。0 表示从最新记录开始，不能与 page 或 page_size 同传。" minimum(0) Format(uint64)
// @Param limit query int false "游标模式每次返回的最大条数，默认 20。与 page 同传时作为每页条数。" minimum(1) maximum(100)
// @Success 200 {object} response.Body[service.AccountInsightPage]
// @Success 200 {object} response.Body[[]model.AccountInsight]
// @Failure 400
// @Router /api/v1/account-insights [get]
func (h *AccountInsight) List(w http.ResponseWriter, r *http.Request) {
	query, err := request.ParseAccountInsightQuery(r.URL.RawQuery)
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	var data any
	if query.Page > 0 {
		data, err = h.insights.ListPage(r.Context(), query)
	} else {
		// 旧的 before_id / limit 请求继续返回数组。
		data, err = h.insights.List(r.Context(), query)
	}
	if err != nil {
		writeAccountInsightError(w, err)
		return
	}
	response.OK(w, data)
}

func writeAccountInsightError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrAccountInsightNotFound):
		response.Error(w, http.StatusNotFound, "账户报表不存在")
	case errors.Is(err, service.ErrDatabaseDisabled):
		response.Error(w, http.StatusServiceUnavailable, "MySQL 未启用")
	default:
		response.Error(w, http.StatusInternalServerError, "查询账户报表失败")
	}
}
