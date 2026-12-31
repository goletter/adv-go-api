// Package pagination 提供与数据库实现无关的页码分页。
package pagination

import (
	"context"
	"errors"
	"math"
)

const (
	DefaultPageSize = 20
	MaxPageSize     = 100
)

type Params struct {
	Page     int
	PageSize int
}

// Query 将通用分页参数与业务筛选条件组合在一起。
type Query[F any] struct {
	Params
	Filter F
}

type Page[T any] struct {
	List       []T   `json:"list"`
	Page       int   `json:"page" minimum:"1" example:"1"`
	PageSize   int   `json:"page_size" minimum:"1" maximum:"100" example:"20"`
	Total      int64 `json:"total" minimum:"0" format:"int64"`
	TotalPages int64 `json:"total_pages" minimum:"0" format:"int64"`
}

// Source 的统计和列表使用同一份筛选条件，排序由数据源决定。
type Source[T, F any] interface {
	Count(ctx context.Context, filter F) (int64, error)
	List(ctx context.Context, filter F, offset, limit int) ([]T, error)
}

// Limit 也可供无需统计总数的游标查询使用。
func (p Params) Limit() int {
	if p.PageSize <= 0 {
		return DefaultPageSize
	}
	return min(p.PageSize, MaxPageSize)
}

func (p Params) offset() (int, error) {
	index := max(p.Page, 1) - 1
	size := p.Limit()
	if index > math.MaxInt/size {
		return 0, errors.New("page 超出范围")
	}
	return index * size, nil
}

// Fetch 先统计总数，空页跳过列表查询，并保证 list 序列化为数组。
func Fetch[T, F any](ctx context.Context, source Source[T, F], q Query[F]) (Page[T], error) {
	offset, err := q.offset()
	if err != nil {
		return Page[T]{}, err
	}
	total, err := source.Count(ctx, q.Filter)
	if err != nil {
		return Page[T]{}, err
	}
	page := Page[T]{
		List:     []T{},
		Page:     max(q.Page, 1),
		PageSize: q.Limit(),
		Total:    total,
	}
	if total > 0 {
		page.TotalPages = (total-1)/int64(page.PageSize) + 1
	}
	if int64(offset) >= total {
		return page, nil
	}
	rows, err := source.List(ctx, q.Filter, offset, page.PageSize)
	if err != nil {
		return Page[T]{}, err
	}
	if rows != nil {
		page.List = rows
	}
	return page, nil
}
