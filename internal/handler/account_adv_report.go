package handler

import (
	"bytes"
	"errors"
	"net/http"
	"strconv"

	"adv/internal/model"
	"adv/internal/request"
	"adv/internal/response"
	"adv/internal/service"
	"adv/pkg/excel"
)

type AccountAdvReport struct {
	reports *service.AccountAdvReportService
}

func NewAccountAdvReport(reports *service.AccountAdvReportService) *AccountAdvReport {
	return &AccountAdvReport{reports: reports}
}

func (h *AccountAdvReport) List(w http.ResponseWriter, r *http.Request) {
	q, err := request.ParseAccountAdvReportQuery(r.URL.RawQuery)
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	var data any
	if q.Page > 0 {
		data, err = h.reports.ListPage(r.Context(), q)
	} else {
		data, err = h.reports.List(r.Context(), q)
	}
	if err != nil {
		writeAdvReportError(w, err, "查询广告报表失败")
		return
	}
	response.OK(w, data)
}

func (h *AccountAdvReport) Export(w http.ResponseWriter, r *http.Request) {
	f, err := request.ParseAccountAdvReportExport(r.URL.RawQuery)
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	headers := []string{
		"记录 ID", "账户编号", "原始花费", "换算后花费", "广告系列名称", "广告系列 ID",
		"覆盖人数", "展示次数", "频次", "链接点击量", "CPC", "购物次数", "单次购物成本", "ROAS",
		"完成注册次数", "注册成本", "开始日期", "结束日期", "创建时间", "更新时间",
	}
	ctx, cancel := exportContext(w, r)
	defer cancel()
	var buf bytes.Buffer
	err = excel.ExportRows(&buf, "广告报表", headers, func(write func([]string) error) error {
		return h.reports.ForEach(ctx, f, func(row model.AccountAdvReport) error {
			return write([]string{
				strconv.FormatUint(row.ID, 10), row.Code, textValue(row.Spend), textValue(row.Dollar), textValue(row.CampaignName), textValue(row.CampaignID),
				textValue(row.Reach), textValue(row.Impressions), textValue(row.Frequency), textValue(row.Clicks), textValue(row.CPC), textValue(row.Purchase), textValue(row.CostPerPurchase), textValue(row.ROAS),
				textValue(row.Reg), textValue(row.CostPerReg), textValue(row.StartAt), textValue(row.EndAt), reportTime(row.CreatedAt), reportTime(row.UpdatedAt),
			})
		})
	})
	if err != nil {
		writeAdvReportError(w, err, "导出广告报表失败")
		return
	}
	sendWorkbook(w, r, "account-adv-reports.xlsx", &buf)
}

func textValue(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func writeAdvReportError(w http.ResponseWriter, err error, message string) {
	if errors.Is(err, service.ErrDatabaseDisabled) {
		response.Error(w, http.StatusServiceUnavailable, "MySQL 未启用")
		return
	}
	response.Error(w, http.StatusInternalServerError, message)
}
