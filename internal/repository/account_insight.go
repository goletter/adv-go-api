// Package repository 负责数据库查询，不处理 HTTP 参数或分页策略。
package repository

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"adv/internal/model"
)

const accountInsightColumns = "id, name, code, spend, start_at, end_at"

type AccountInsight struct {
	db *gorm.DB
}

func NewAccountInsight(db *gorm.DB) *AccountInsight {
	return &AccountInsight{db: db}
}

// 每次查询使用独立的 GORM 会话，统计和列表共用相同的账户筛选条件。
func (r *AccountInsight) query(ctx context.Context, code string) *gorm.DB {
	query := r.db.WithContext(ctx).Table("account_insights")
	if code != "" {
		query = query.Where("code = ?", code)
	}
	return query
}

func (r *AccountInsight) Count(ctx context.Context, code string) (int64, error) {
	var total int64
	if err := r.query(ctx, code).Count(&total).Error; err != nil {
		return 0, fmt.Errorf("统计账户报表失败: %w", err)
	}
	return total, nil
}

func (r *AccountInsight) FindByID(ctx context.Context, id uint64) (*model.AccountInsight, error) {
	var row model.AccountInsight
	err := r.query(ctx, "").Select(accountInsightColumns).Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("查询账户报表详情失败: %w", err)
	}
	return &row, nil
}

func (r *AccountInsight) List(ctx context.Context, filter model.AccountInsightFilter) ([]model.AccountInsight, error) {
	query := r.query(ctx, filter.Code)
	if filter.BeforeID > 0 {
		query = query.Where("id < ?", filter.BeforeID)
	}
	var rows []model.AccountInsight
	err := query.Select(accountInsightColumns).
		Order("id DESC").Offset(filter.Offset).Limit(filter.Limit).
		Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("查询账户报表失败: %w", err)
	}
	return rows, nil
}
