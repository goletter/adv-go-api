package pagination

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
)

// Parse 读取 page 和 page_size。其他参数留给业务层校验。
func Parse(values url.Values) (Params, error) {
	return parse(values, "page_size")
}

// ParseWithLimit 允许旧接口用 limit 代替 page_size。
func ParseWithLimit(values url.Values) (Params, error) {
	if !values.Has("limit") {
		return Parse(values)
	}
	if values.Has("page_size") {
		return Params{}, errors.New("limit 和 page_size 只能指定一个")
	}
	return parse(values, "limit")
}

func parse(values url.Values, sizeKey string) (Params, error) {
	p := Params{Page: 1, PageSize: DefaultPageSize}
	if len(values["page"]) > 1 || len(values[sizeKey]) > 1 {
		return Params{}, errors.New("查询参数不能重复")
	}
	if values.Has("page") {
		n, err := strconv.Atoi(values.Get("page"))
		if err != nil || n < 1 {
			return Params{}, errors.New("page 必须是正整数")
		}
		p.Page = n
	}
	if values.Has(sizeKey) {
		n, err := strconv.Atoi(values.Get(sizeKey))
		if err != nil || n < 1 || n > MaxPageSize {
			return Params{}, fmt.Errorf("%s 必须是 1 到 %d 之间的整数", sizeKey, MaxPageSize)
		}
		p.PageSize = n
	}
	_, err := p.offset()
	return p, err
}
