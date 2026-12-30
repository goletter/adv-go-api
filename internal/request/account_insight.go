// Package request 解析和校验 HTTP 入参。
package request

import (
	"errors"
	"net/url"
	"strconv"
	"unicode/utf8"

	"adv/internal/service"
	"adv/pkg/pagination"
)

func ParseAccountInsightID(raw string) (uint64, error) {
	id, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || id == 0 {
		return 0, errors.New("账户报表 ID 必须是正整数")
	}
	return id, nil
}

// ParseAccountInsightQuery 默认按页码查询，兼容仅传 limit 或 before_id 的游标请求。
func ParseAccountInsightQuery(raw string) (service.AccountInsightQuery, error) {
	var query service.AccountInsightQuery
	params, err := url.ParseQuery(raw)
	if err != nil {
		return query, errors.New("查询参数格式错误")
	}
	if params.Has("before_id") && (params.Has("page") || params.Has("page_size")) {
		return query, errors.New("before_id 不能与 page 或 page_size 同时使用")
	}
	query.Params, err = pagination.ParseWithLimit(params)
	if err != nil {
		return query, err
	}
	if params.Has("before_id") || (params.Has("limit") && !params.Has("page")) {
		query.Page = 0
	}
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
			query.Filter.Code = value
		case "page", "page_size", "limit":
			continue
		case "before_id":
			query.Filter.BeforeID, err = strconv.ParseUint(value, 10, 64)
			if err != nil {
				return query, errors.New("before_id 必须是非负整数")
			}
		default:
			return query, errors.New("仅支持 code、page、page_size、before_id 和 limit 参数")
		}
	}
	return query, nil
}
