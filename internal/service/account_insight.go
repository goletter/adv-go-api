package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
)

var ErrDatabaseDisabled = errors.New("MySQL 未启用")

const (
	DefaultAccountInsightLimit = 20
	MaxAccountInsightLimit     = 100
)

type AccountInsight struct {
	ID      uint64     `json:"id"`
	Name    string     `json:"name"`
	Code    string     `json:"code"`
	Spend   string     `json:"spend"` // 保留 DECIMAL(8,2) 的精度
	StartAt *time.Time `json:"start_at"`
	EndAt   *time.Time `json:"end_at"`
}

type AccountInsightQuery struct {
	Code     string // 留空时查询所有账户
	Page     int    // 页码从 1 开始
	BeforeID uint64 // 游标模式下传上一页最后一条记录的 ID
	Limit    int    // 默认 20，最多 100
}

type AccountInsightPage struct {
	List       []AccountInsight `json:"list"`
	Page       int              `json:"page"`
	PageSize   int              `json:"page_size"`
	Total      int64            `json:"total"`
	TotalPages int64            `json:"total_pages"`
}

func (q AccountInsightQuery) pageSize() int {
	if q.Limit <= 0 {
		return DefaultAccountInsightLimit
	}
	return min(q.Limit, MaxAccountInsightLimit)
}

type AccountInsightService struct {
	db *gorm.DB
}

func NewAccountInsightService(db *gorm.DB) *AccountInsightService {
	return &AccountInsightService{db: db}
}

func (s *AccountInsightService) query(ctx context.Context, code string) *gorm.DB {
	query := s.db.WithContext(ctx).Table("account_insights")
	if code != "" {
		query = query.Where("code = ?", code)
	}
	return query
}

// List 按 ID 游标翻页，无需统计总数。
func (s *AccountInsightService) List(ctx context.Context, q AccountInsightQuery) ([]AccountInsight, error) {
	if s.db == nil {
		return nil, ErrDatabaseDisabled
	}

	query := s.query(ctx, q.Code)
	if q.BeforeID > 0 {
		query = query.Where("id < ?", q.BeforeID)
	}
	return fetchAccountInsights(query, q.pageSize())
}

// ListPage 按筛选后的记录总数计算页数，超出末页时返回空列表。
func (s *AccountInsightService) ListPage(ctx context.Context, q AccountInsightQuery) (AccountInsightPage, error) {
	if s.db == nil {
		return AccountInsightPage{}, ErrDatabaseDisabled
	}

	result := AccountInsightPage{
		List:     []AccountInsight{},
		Page:     max(q.Page, 1),
		PageSize: q.pageSize(),
	}
	query := s.query(ctx, q.Code)
	if err := query.Session(&gorm.Session{}).Count(&result.Total).Error; err != nil {
		return AccountInsightPage{}, fmt.Errorf("统计账户报表失败: %w", err)
	}
	if result.Total > 0 {
		result.TotalPages = (result.Total-1)/int64(result.PageSize) + 1
	}
	if int64(result.Page) > result.TotalPages {
		return result, nil
	}

	offset := (result.Page - 1) * result.PageSize
	rows, err := fetchAccountInsights(query.Offset(offset), result.PageSize)
	if err != nil {
		return AccountInsightPage{}, err
	}
	result.List = rows
	return result, nil
}

func fetchAccountInsights(query *gorm.DB, limit int) ([]AccountInsight, error) {
	var rows []AccountInsight
	err := query.Select("id, name, code, spend, start_at, end_at").
		Order("id DESC").Limit(limit).Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("查询账户报表失败: %w", err)
	}
	return rows, nil
}
