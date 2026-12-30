package request

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"adv/internal/model"
	"adv/internal/service"
	"adv/pkg/pagination"
)

const maxDemandBody = 16 << 10

func ParseAccountDemandID(raw string) (uint64, error) {
	id, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || id == 0 {
		return 0, errors.New("账户需求 ID 必须是正整数")
	}
	return id, nil
}

func validDemandType(v int8) bool {
	switch v {
	case 2, 3, 4, 6, 7:
		return true
	}
	return false
}

func ParseAccountDemandQuery(raw string) (service.AccountDemandQuery, error) {
	var q service.AccountDemandQuery
	params, err := url.ParseQuery(raw)
	if err != nil {
		return q, errors.New("查询参数格式错误")
	}
	q.Params, err = pagination.Parse(params)
	if err != nil {
		return q, err
	}
	ids := map[string]*string{
		"batch_id": &q.Filter.BatchID, "order_no": &q.Filter.OrderNo, "code": &q.Filter.Code,
		"user_id": &q.Filter.UserID, "biz_id": &q.Filter.BizID, "transaction_id": &q.Filter.TransactionID,
	}
	for key, values := range params {
		if len(values) != 1 {
			return q, errors.New("查询参数不能重复")
		}
		value := values[0]
		switch key {
		case "page", "page_size":
			continue
		case "type":
			n, err := strconv.ParseInt(value, 10, 8)
			if err != nil || !validDemandType(int8(n)) {
				return q, errors.New("type 必须为 2、3、4、6 或 7")
			}
			q.Filter.Type = new(int8(n))
		case "status":
			n, err := strconv.ParseInt(value, 10, 8)
			if err != nil || n < 0 || n > 3 {
				return q, errors.New("status 必须为 0 到 3 的整数")
			}
			q.Filter.Status = new(int8(n))
		default:
			dest, ok := ids[key]
			if !ok {
				return q, errors.New("不支持的账户需求查询参数")
			}
			if !utf8.ValidString(value) || utf8.RuneCountInString(value) > 100 {
				return q, errors.New(key + " 必须是有效的 UTF-8 字符串，最多 100 个字符")
			}
			*dest = strings.TrimSpace(value)
		}
	}
	return q, nil
}

func ParseAccountDemand(w http.ResponseWriter, r *http.Request) (model.AccountDemandWrite, error) {
	var input model.AccountDemandWrite
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxDemandBody))
	if err != nil || !utf8.Valid(body) {
		return input, errors.New("请求体必须是有效的 UTF-8，且不能超过 16 KiB")
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	if token, err := dec.Token(); err != nil || token != json.Delim('{') {
		return input, errors.New("请求体必须是 JSON 对象")
	}
	d := &input.Values
	// 只有这里列出的字段可以写入，id 和时间戳由服务维护。
	fields := map[string]any{
		"batch_id": &d.BatchID, "order_no": &d.OrderNo, "code": &d.Code,
		"type": &d.Type, "step": &d.Step, "money": &d.Money,
		"user_id": &d.UserID, "biz_id": &d.BizID, "transaction_id": &d.TransactionID,
		"retry_count": &d.RetryCount, "remark": &d.Remark, "status": &d.Status,
	}
	for dec.More() {
		token, err := dec.Token()
		if err != nil {
			return input, errors.New("请求体 JSON 格式错误")
		}
		key, _ := token.(string)
		dest, ok := fields[key]
		if !ok || slices.Contains(input.Columns, key) {
			return input, errors.New("请求体包含未知、只读或重复字段")
		}
		if err := decodeDemandField(dec, key, dest); err != nil {
			return input, err
		}
		input.Columns = append(input.Columns, key)
	}
	if token, err := dec.Token(); err != nil || token != json.Delim('}') || dec.Decode(new(any)) != io.EOF {
		return input, errors.New("请求体只能包含一个 JSON 对象")
	}
	if r.Method == http.MethodPost && (d.OrderNo == "" || d.Code == "" || d.Type == 0) {
		return input, errors.New("新增账户需求必须提供 order_no、code 和 type")
	}
	switch {
	case len(input.Columns) == 0:
		return input, errors.New("至少提供一个可修改字段")
	case slices.Contains(input.Columns, "type") && !validDemandType(d.Type):
		return input, errors.New("type 必须为 2、3、4、6 或 7")
	case d.Status < 0 || d.Status > 3:
		return input, errors.New("status 必须为 0 到 3 的整数")
	case d.Step < 0 || d.RetryCount < 0:
		return input, errors.New("step 和 retry_count 必须为 0 到 127 的整数")
	}
	return input, nil
}

func decodeDemandField(dec *json.Decoder, key string, dest any) error {
	var raw json.RawMessage
	if err := dec.Decode(&raw); err != nil || json.Unmarshal(raw, dest) != nil {
		return errors.New(key + " 格式或取值范围错误")
	}
	if _, nullable := dest.(**string); !nullable && string(raw) == "null" {
		return errors.New(key + " 不能为 null")
	}
	var text *string
	switch v := dest.(type) {
	case *string:
		text = v
	case **string:
		text = *v
	}
	if text != nil {
		limit := 100
		if key == "remark" {
			limit = 500
		} else {
			*text = strings.TrimSpace(*text)
		}
		if (key == "order_no" || key == "code") && *text == "" {
			return errors.New(key + " 不能为空")
		}
		if utf8.RuneCountInString(*text) > limit {
			return fmt.Errorf("%s 最多 %d 个字符", key, limit)
		}
	}
	return nil
}
