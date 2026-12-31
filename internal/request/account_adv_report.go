package request

import (
	"errors"
	"net/url"
	"time"
	"unicode/utf8"

	"adv/internal/model"
	"adv/internal/service"
)

func ParseAccountAdvReportQuery(raw string) (service.AccountAdvReportQuery, error) {
	var q service.AccountAdvReportQuery
	params, err := url.ParseQuery(raw)
	if err != nil {
		return q, errors.New("查询参数格式错误")
	}
	q.Filter, err = takeAdvFilters(params)
	if err != nil {
		return q, err
	}
	base, err := parseReportQuery(params)
	if err != nil {
		return q, err
	}
	q.Params = base.Params
	q.Filter.Code = base.Filter.Code
	q.Filter.BeforeID = base.Filter.BeforeID
	return q, nil
}

func ParseAccountAdvReportExport(raw string) (model.AccountAdvReportFilter, error) {
	params, err := url.ParseQuery(raw)
	if err != nil {
		return model.AccountAdvReportFilter{}, errors.New("查询参数格式错误")
	}
	f, err := takeAdvFilters(params)
	if err != nil {
		return f, err
	}
	for key := range params {
		if key != "code" {
			return f, errors.New("导出仅支持 code、campaign_id、start_at 和 end_at 参数")
		}
	}
	if len(params["code"]) > 1 {
		return f, errors.New("查询参数不能重复")
	}
	f.Code = params.Get("code")
	return f, validateInsightCode(f.Code)
}

// 提取广告报表特有参数，其他参数交给通用报表校验。
func takeAdvFilters(params url.Values) (model.AccountAdvReportFilter, error) {
	var f model.AccountAdvReportFilter
	for _, key := range []string{"campaign_id", "start_at", "end_at"} {
		if len(params[key]) > 1 {
			return f, errors.New("查询参数不能重复")
		}
		value := params.Get(key)
		params.Del(key)
		if value == "" {
			continue
		}
		if key == "campaign_id" {
			if !utf8.ValidString(value) || utf8.RuneCountInString(value) > 100 {
				return f, errors.New("campaign_id 必须是有效的 UTF-8 字符串，最多 100 个字符")
			}
			f.CampaignID = value
			continue
		}
		if _, err := time.Parse(time.DateOnly, value); err != nil {
			return f, errors.New(key + " 必须是有效日期，格式为 YYYY-MM-DD")
		}
		if key == "start_at" {
			f.StartAt = value
		} else {
			f.EndAt = value
		}
	}
	if f.StartAt != "" && f.EndAt != "" && f.StartAt > f.EndAt {
		return f, errors.New("start_at 不能晚于 end_at")
	}
	return f, nil
}
