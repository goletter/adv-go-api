package handler

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"adv/internal/logging"
)

// HTTP 写入时限从请求头读完时开始计时，必须在查询和生成工作簿之前延长。
// 仅对当前导出请求生效，为超时后的错误响应和下载预留时间。
func exportContext(w http.ResponseWriter, r *http.Request) (context.Context, context.CancelFunc) {
	deadline := time.Now().Add(5 * time.Minute)
	err := http.NewResponseController(w).SetWriteDeadline(deadline.Add(time.Minute))
	if err != nil && !errors.Is(err, http.ErrNotSupported) {
		logging.FromContext(r.Context()).Warn("设置报表导出写入时限失败", "error", err)
	}
	return context.WithDeadline(r.Context(), deadline)
}

func sendWorkbook(w http.ResponseWriter, r *http.Request, filename string, buf *bytes.Buffer) {
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Content-Length", strconv.Itoa(buf.Len()))
	if r.Method != http.MethodHead {
		if _, err := buf.WriteTo(w); err != nil {
			logging.FromContext(r.Context()).Warn("报表下载中断", "error", err)
			panic(http.ErrAbortHandler)
		}
	}
}

func reportTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.RFC3339Nano)
}
