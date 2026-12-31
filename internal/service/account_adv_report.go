package service

import (
	"context"

	"adv/internal/model"
	"adv/pkg/pagination"
)

type AccountAdvReportQuery = pagination.Query[model.AccountAdvReportFilter]
type AccountAdvReportPage = pagination.Page[model.AccountAdvReport]
type AccountAdvReportRepository = pagination.Source[model.AccountAdvReport, model.AccountAdvReportFilter]

type AccountAdvReportService struct{ repo AccountAdvReportRepository }

func NewAccountAdvReportService(repo AccountAdvReportRepository) *AccountAdvReportService {
	return &AccountAdvReportService{repo: repo}
}

func (s *AccountAdvReportService) ListPage(ctx context.Context, q AccountAdvReportQuery) (AccountAdvReportPage, error) {
	if s.repo == nil {
		return AccountAdvReportPage{}, ErrDatabaseDisabled
	}
	return pagination.Fetch(ctx, s.repo, q)
}

func (s *AccountAdvReportService) List(ctx context.Context, q AccountAdvReportQuery) ([]model.AccountAdvReport, error) {
	if s.repo == nil {
		return nil, ErrDatabaseDisabled
	}
	return s.repo.List(ctx, q.Filter, 0, q.Limit())
}

func (s *AccountAdvReportService) ForEach(ctx context.Context, f model.AccountAdvReportFilter, visit func(model.AccountAdvReport) error) error {
	if s.repo == nil {
		return ErrDatabaseDisabled
	}
	return walkReport(ctx, func(before uint64, limit int) ([]model.AccountAdvReport, error) {
		f.BeforeID = before
		return s.repo.List(ctx, f, 0, limit)
	}, func(row model.AccountAdvReport) uint64 { return row.ID }, visit)
}
