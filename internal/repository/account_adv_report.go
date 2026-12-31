package repository

import (
	"context"

	"gorm.io/gorm"

	"adv/internal/model"
)

// DATE 不包含时区，按日历日期读取，避免被驱动转换成带时区的时间戳。
const advReportColumns = `id, code, spend, dollar, campaign_name, campaign_id,
 reach, impressions, frequency, clicks, cpc, purchase, cost_per_purchase, roas,
 reg, cost_per_reg, CAST(start_at AS CHAR) AS start_at, CAST(end_at AS CHAR) AS end_at,
 created_at, updated_at`

type AccountAdvReport struct{ db *gorm.DB }

func NewAccountAdvReport(db *gorm.DB) *AccountAdvReport { return &AccountAdvReport{db: db} }

func (r *AccountAdvReport) query(ctx context.Context, f model.AccountAdvReportFilter) *gorm.DB {
	q := r.db.WithContext(ctx).Table("account_adv_reports")
	if f.Code != "" {
		q = q.Where("code = ?", f.Code)
	}
	if f.CampaignID != "" {
		q = q.Where("campaign_id = ?", f.CampaignID)
	}
	if f.StartAt != "" {
		q = q.Where("start_at >= ?", f.StartAt)
	}
	if f.EndAt != "" {
		q = q.Where("end_at <= ?", f.EndAt)
	}
	if f.BeforeID > 0 {
		q = q.Where("id < ?", f.BeforeID)
	}
	return q
}

func (r *AccountAdvReport) Count(ctx context.Context, f model.AccountAdvReportFilter) (int64, error) {
	var total int64
	err := r.query(ctx, f).Count(&total).Error
	return total, err
}

func (r *AccountAdvReport) List(ctx context.Context, f model.AccountAdvReportFilter, offset, limit int) ([]model.AccountAdvReport, error) {
	rows := []model.AccountAdvReport{}
	err := r.query(ctx, f).Select(advReportColumns).Order("id DESC").Offset(offset).Limit(limit).Find(&rows).Error
	return rows, err
}
