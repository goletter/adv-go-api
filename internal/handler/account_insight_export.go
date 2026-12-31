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

func (h *AccountInsight) Export(w http.ResponseWriter, r *http.Request) {
	code, err := request.ParseAccountInsightExport(r.URL.RawQuery)
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	// 文件生成成功后再发送下载头，避免查询中途失败时返回残缺文件。
	ctx, cancel := exportContext(w, r)
	defer cancel()
	var buf bytes.Buffer
	headers := []string{"记录 ID", "账户名称", "账户编号", "花费", "开始时间", "结束时间"}
	err = excel.ExportRows(&buf, "账户报表", headers, func(write func([]string) error) error {
		return h.insights.ForEach(ctx, code, func(row model.AccountInsight) error {
			return write([]string{strconv.FormatUint(row.ID, 10), row.Name, row.Code, row.Spend, reportTime(row.StartAt), reportTime(row.EndAt)})
		})
	})
	if err != nil {
		if errors.Is(err, service.ErrDatabaseDisabled) {
			writeAccountInsightError(w, err)
			return
		}
		response.Error(w, http.StatusInternalServerError, "导出账户报表失败")
		return
	}
	sendWorkbook(w, r, "account-insights.xlsx", &buf)
}
