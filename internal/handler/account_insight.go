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
	ForEach(context.Context, string, func(model.AccountInsight) error) error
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
