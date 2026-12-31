package request

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
)

const maxProxyBody = 16 << 10

type ProxyInput struct {
	URL string `json:"url" format:"uri" example:"http://127.0.0.1:7890"` // 支持 http、https、socks5、socks5h。不接受查询参数、片段及根路径以外的路径。
}

func ParseProxyURL(w http.ResponseWriter, r *http.Request) (string, error) {
	var body ProxyInput
	r.Body = http.MaxBytesReader(w, r.Body, maxProxyBody)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		return "", errors.New("请求体必须是包含 url 的 JSON 对象")
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return "", errors.New("请求体只能包含一个 JSON 对象")
	}
	return body.URL, nil
}

func ParseProxyID(raw string) (uint64, error) {
	id, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || id == 0 {
		return 0, errors.New("代理 ID 必须是正整数")
	}
	return id, nil
}
