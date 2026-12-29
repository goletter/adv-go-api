package middleware

import "net/http"

// recorder 记住实际发送的状态码和响应体，避免异常恢复时二次写入。
type recorder struct {
	http.ResponseWriter
	status  int
	output  logBody
	aborted bool
}

func (w *recorder) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Flush 也会提交响应头。记录隐式的 200，避免后续异常追加错误响应。
func (w *recorder) FlushError() error {
	err := http.NewResponseController(w.ResponseWriter).Flush()
	if err == nil && w.status == 0 {
		w.status = http.StatusOK
	}
	return err
}

func (w *recorder) WriteHeader(status int) {
	if status >= 100 && status < 200 && status != http.StatusSwitchingProtocols {
		w.ResponseWriter.WriteHeader(status)
		return
	}
	if w.status == 0 {
		w.ResponseWriter.WriteHeader(status)
		w.status = status
	}
}

func (w *recorder) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	n, err := w.ResponseWriter.Write(body)
	w.output.Write(body[:n])
	return n, err
}

func (w *recorder) statusCode() int {
	if w.status == 0 && !w.aborted {
		return http.StatusOK
	}
	return w.status
}
