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
	List(context.Context, service.AccountInsightQuery) ([]model.AccountInsight, error)
	ListPage(context.Context, service.AccountInsightQuery) (service.AccountInsightPage, error)
}

type AccountInsight struct {
	insights accountInsightService
}

func NewAccountInsight(insights accountInsightService) *AccountInsight {
	return &AccountInsight{insights: insights}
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
		if errors.Is(err, service.ErrDatabaseDisabled) {
			response.Error(w, http.StatusServiceUnavailable, "MySQL 未启用")
		} else {
			response.Error(w, http.StatusInternalServerError, "查询账户报表失败")
		}
		return
	}
	response.OK(w, data)
}
