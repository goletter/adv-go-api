package middleware

import (
	"bytes"
	"encoding/json"
	"io"
	"net/url"
	"strings"
)

const (
	maxLogBytes = 64 << 10
	redacted    = "[REDACTED]"
	omitted     = "[OMITTED]"
)

// 只复制实际读写的字节，不预读请求体，也不限制业务请求和响应的大小。
type logBody struct {
	data []byte
	size int64
}

func (b *logBody) capture(body io.ReadCloser) io.ReadCloser {
	return struct {
		io.Reader
		io.Closer
	}{io.TeeReader(body, b), body}
}

func (b *logBody) Write(p []byte) (int, error) {
	b.size += int64(len(p))
	if b.size <= maxLogBytes {
		b.data = append(b.data, p...)
	} else {
		b.data = nil
	}
	return len(p), nil
}

func (b *logBody) value() any {
	if b.size == 0 {
		return nil
	}
	if b.size > maxLogBytes {
		return map[string]any{"omitted": true, "bytes": b.size}
	}

	// 不记录原始片段，避免不完整的 JSON 绕过字段脱敏。
	data := bytes.TrimSpace(b.data)
	if len(data) == 0 || (data[0] != '{' && data[0] != '[') || !json.Valid(data) {
		return omitted
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber() // 保留大整数 ID 的精度。
	var value any
	if err := decoder.Decode(&value); err != nil {
		return omitted
	}
	return sanitize("", value)
}

func logInput(rawQuery string, body *logBody) map[string]any {
	input := map[string]any{"body": body.value()}
	if rawQuery == "" {
		return input
	}
	if len(rawQuery) > maxLogBytes {
		input["query"] = omitted
		return input
	}
	params, err := url.ParseQuery(rawQuery)
	if err != nil {
		input["query"] = omitted
		return input
	}
	query := make(map[string]any, len(params))
	for key, values := range params {
		if len(values) == 1 {
			query[key] = sanitize(key, values[0])
		} else {
			query[key] = omitted
		}
	}
	input["query"] = query
	return input
}

var keyNormalizer = strings.NewReplacer("_", "", "-", "", ".", "")

func sensitiveKey(key string) bool {
	switch key {
	case "auth", "key", "pass", "pwd", "sign", "bearer":
		return true
	}
	for _, part := range []string{
		"token", "password", "passwd", "secret", "apikey", "accesskey", "privatekey",
		"authorization", "cookie", "session", "signature", "credential",
	} {
		if strings.Contains(key, part) {
			return true
		}
	}
	return false
}

func sanitize(key string, value any) any {
	key = keyNormalizer.Replace(strings.ToLower(strings.TrimSpace(key)))
	if sensitiveKey(key) {
		return redacted
	}
	switch v := value.(type) {
	case map[string]any:
		for k, item := range v {
			v[k] = sanitize(k, item)
		}
	case []any:
		for i, item := range v {
			v[i] = sanitize(key, item)
		}
	case string:
		// 代理 URL 只保留协议和主机，移除用户名、密码、路径和查询参数。
		if strings.HasSuffix(key, "url") || strings.Contains(v, "://") {
			u, err := url.Parse(strings.TrimSpace(v))
			if err != nil || u.Scheme == "" || u.Hostname() == "" {
				return redacted
			}
			return u.Scheme + "://" + u.Host
		}
	}
	return value
}
