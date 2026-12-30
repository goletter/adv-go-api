package service

import (
	"context"
	"errors"

	"adv/internal/model"
	"adv/pkg/pagination"
)

var ErrAccountDemandNotFound = errors.New("账户需求不存在")

type AccountDemandQuery = pagination.Query[model.AccountDemandFilter]
type AccountDemandPage = pagination.Page[model.AccountDemand]

type AccountDemandRepository interface {
	pagination.Source[model.AccountDemand, model.AccountDemandFilter]
	FindByID(context.Context, uint64) (*model.AccountDemand, error)
	Create(context.Context, model.AccountDemandWrite) (*model.AccountDemand, error)
	Update(context.Context, uint64, model.AccountDemandWrite) (*model.AccountDemand, error)
	Delete(context.Context, uint64) (bool, error)
}

type AccountDemandService struct {
	repo AccountDemandRepository
}

func NewAccountDemandService(repo AccountDemandRepository) *AccountDemandService {
	return &AccountDemandService{repo: repo}
}

func (s *AccountDemandService) List(ctx context.Context, q AccountDemandQuery) (AccountDemandPage, error) {
	if s.repo == nil {
		return AccountDemandPage{}, ErrDatabaseDisabled
	}
	return pagination.Fetch(ctx, s.repo, q)
}

func (s *AccountDemandService) Detail(ctx context.Context, id uint64) (*model.AccountDemand, error) {
	if s.repo == nil {
		return nil, ErrDatabaseDisabled
	}
	return requireDemand(s.repo.FindByID(ctx, id))
}

func (s *AccountDemandService) Create(ctx context.Context, input model.AccountDemandWrite) (*model.AccountDemand, error) {
	if s.repo == nil {
		return nil, ErrDatabaseDisabled
	}
	return s.repo.Create(ctx, input)
}

func (s *AccountDemandService) Update(ctx context.Context, id uint64, input model.AccountDemandWrite) (*model.AccountDemand, error) {
	if s.repo == nil {
		return nil, ErrDatabaseDisabled
	}
	return requireDemand(s.repo.Update(ctx, id, input))
}

func requireDemand(row *model.AccountDemand, err error) (*model.AccountDemand, error) {
	if err == nil && row == nil {
		return nil, ErrAccountDemandNotFound
	}
	return row, err
}

func (s *AccountDemandService) Delete(ctx context.Context, id uint64) error {
	if s.repo == nil {
		return ErrDatabaseDisabled
	}
	deleted, err := s.repo.Delete(ctx, id)
	if err == nil && !deleted {
		return ErrAccountDemandNotFound
	}
	return err
}
