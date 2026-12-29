package handler

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"unicode/utf8"

	"adv/internal/response"
	"adv/internal/service"
)

type accountInsightService interface {
	List(context.Context, service.AccountInsightQuery) ([]service.AccountInsight, error)
	ListPage(context.Context, service.AccountInsightQuery) (service.AccountInsightPage, error)
}

type AccountInsight struct {
	insights accountInsightService
}

func NewAccountInsight(insights accountInsightService) *AccountInsight {
	return &AccountInsight{insights: insights}
}

func (h *AccountInsight) List(w http.ResponseWriter, r *http.Request) {
	query, err := parseAccountInsightQuery(r.URL.RawQuery)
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

func parseAccountInsightQuery(raw string) (service.AccountInsightQuery, error) {
	var query service.AccountInsightQuery
	params, err := url.ParseQuery(raw)
	if err != nil {
		return query, errors.New("查询参数格式错误")
	}
	if params.Has("before_id") && (params.Has("page") || params.Has("page_size")) {
		return query, errors.New("before_id 不能与 page 或 page_size 同时使用")
	}
	if params.Has("limit") && params.Has("page_size") {
		return query, errors.New("limit 和 page_size 只能指定一个")
	}
	if !params.Has("before_id") && !params.Has("limit") {
		query.Page = 1
	}
	query.Limit = service.DefaultAccountInsightLimit
	for key, values := range params {
		if len(values) != 1 {
			return query, errors.New("查询参数不能重复")
		}
		value := values[0]
		switch key {
		case "code":
			if !utf8.ValidString(value) || utf8.RuneCountInString(value) > 100 {
				return query, errors.New("code 必须是有效的 UTF-8 字符串，最多 100 个字符")
			}
			query.Code = value
		case "page":
			query.Page, err = strconv.Atoi(value)
			if err != nil || query.Page < 1 {
				return query, errors.New("page 必须是正整数")
			}
		case "before_id":
			query.BeforeID, err = strconv.ParseUint(value, 10, 64)
			if err != nil {
				return query, errors.New("before_id 必须是非负整数")
			}
		case "page_size", "limit":
			query.Limit, err = strconv.Atoi(value)
			if err != nil || query.Limit < 1 || query.Limit > service.MaxAccountInsightLimit {
				return query, errors.New(key + " 必须是 1 到 100 之间的整数")
			}
		default:
			return query, errors.New("仅支持 code、page、page_size、before_id 和 limit 参数")
		}
	}
	if query.Page-1 > math.MaxInt/query.Limit {
		return query, errors.New("page 超出范围")
	}
	return query, nil
}
