package service

import (
	"context"
	"errors"

	"adv/internal/model"
)

var (
	ErrDatabaseDisabled       = errors.New("MySQL 未启用")
	ErrAccountInsightNotFound = errors.New("账户报表不存在")
)

const (
	DefaultAccountInsightLimit = 20
	MaxAccountInsightLimit     = 100
)

type AccountInsightQuery struct {
	Code     string // 留空时查询所有账户
	Page     int    // 页码从 1 开始，0 表示使用游标
	BeforeID uint64 // 游标模式下传上一页最后一条记录的 ID
	Limit    int    // 默认 20，最多 100
}

type AccountInsightPage struct {
	List       []model.AccountInsight `json:"list"`
	Page       int                    `json:"page"`
	PageSize   int                    `json:"page_size"`
	Total      int64                  `json:"total"`
	TotalPages int64                  `json:"total_pages"`
}

func (q AccountInsightQuery) pageSize() int {
	if q.Limit <= 0 {
		return DefaultAccountInsightLimit
	}
	return min(q.Limit, MaxAccountInsightLimit)
}

// AccountInsightRepository 未启用 MySQL 时不注入。
type AccountInsightRepository interface {
	// FindByID 未找到记录时返回 nil, nil。
	FindByID(context.Context, uint64) (*model.AccountInsight, error)
	Count(context.Context, string) (int64, error)
	List(context.Context, model.AccountInsightFilter) ([]model.AccountInsight, error)
}

type AccountInsightService struct {
	repo AccountInsightRepository
}

func NewAccountInsightService(repo AccountInsightRepository) *AccountInsightService {
	return &AccountInsightService{repo: repo}
}

func (s *AccountInsightService) Detail(ctx context.Context, id uint64) (*model.AccountInsight, error) {
	if s.repo == nil {
		return nil, ErrDatabaseDisabled
	}
	row, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, ErrAccountInsightNotFound
	}
	return row, nil
}

// List 按 ID 游标翻页，无需统计总数。
func (s *AccountInsightService) List(ctx context.Context, q AccountInsightQuery) ([]model.AccountInsight, error) {
	if s.repo == nil {
		return nil, ErrDatabaseDisabled
	}
	return s.repo.List(ctx, model.AccountInsightFilter{
		Code:     q.Code,
		BeforeID: q.BeforeID,
		Limit:    q.pageSize(),
	})
}

// ListPage 按筛选后的记录总数计算页数，超出末页时返回空列表。
func (s *AccountInsightService) ListPage(ctx context.Context, q AccountInsightQuery) (AccountInsightPage, error) {
	if s.repo == nil {
		return AccountInsightPage{}, ErrDatabaseDisabled
	}

	total, err := s.repo.Count(ctx, q.Code)
	if err != nil {
		return AccountInsightPage{}, err
	}
	result := AccountInsightPage{
		List:     []model.AccountInsight{},
		Page:     max(q.Page, 1),
		PageSize: q.pageSize(),
		Total:    total,
	}
	if total > 0 {
		result.TotalPages = (total-1)/int64(result.PageSize) + 1
	}
	if int64(result.Page) > result.TotalPages {
		return result, nil
	}

	rows, err := s.repo.List(ctx, model.AccountInsightFilter{
		Code:   q.Code,
		Offset: (result.Page - 1) * result.PageSize,
		Limit:  result.PageSize,
	})
	if err != nil {
		return AccountInsightPage{}, err
	}
	result.List = rows
	return result, nil
}
