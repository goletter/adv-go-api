package service

import (
	"context"
	"errors"

	"adv/internal/model"
	"adv/pkg/pagination"
)

var (
	ErrDatabaseDisabled       = errors.New("MySQL 未启用")
	ErrAccountInsightNotFound = errors.New("账户报表不存在")
)

// AccountInsightQuery 的 Page 为 0 时使用 ID 游标。
type AccountInsightQuery = pagination.Query[model.AccountInsightFilter]
type AccountInsightPage = pagination.Page[model.AccountInsight]

// AccountInsightRepository 未启用 MySQL 时不注入。
type AccountInsightRepository interface {
	pagination.Source[model.AccountInsight, model.AccountInsightFilter]
	// FindByID 未找到记录时返回 nil, nil。
	FindByID(context.Context, uint64) (*model.AccountInsight, error)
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
	return s.repo.List(ctx, q.Filter, 0, q.Limit())
}

// ListPage 按筛选后的记录总数计算页数，超出末页时返回空列表。
func (s *AccountInsightService) ListPage(ctx context.Context, q AccountInsightQuery) (AccountInsightPage, error) {
	if s.repo == nil {
		return AccountInsightPage{}, ErrDatabaseDisabled
	}
	return pagination.Fetch(ctx, s.repo, q)
}

// ForEach 按 ID 倒序分批读取，避免导出时加载全部报表或重复统计总数。
func (s *AccountInsightService) ForEach(ctx context.Context, code string, visit func(model.AccountInsight) error) error {
	if s.repo == nil {
		return ErrDatabaseDisabled
	}
	return walkReport(ctx, func(before uint64, limit int) ([]model.AccountInsight, error) {
		return s.repo.List(ctx, model.AccountInsightFilter{Code: code, BeforeID: before}, 0, limit)
	}, func(row model.AccountInsight) uint64 { return row.ID }, visit)
}
