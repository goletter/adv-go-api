package model

import "time"

// AccountAdvReport 对应 account_adv_reports。金额和指标按原始字符串返回。
type AccountAdvReport struct {
	ID              uint64     `json:"id" format:"uint64" minimum:"0"`
	Code            string     `json:"code" maxLength:"100" example:"001"`
	Spend           *string    `json:"spend" extensions:"x-nullable" example:"12.30"`
	Dollar          *string    `json:"dollar" extensions:"x-nullable" example:"1.70"`
	CampaignName    *string    `json:"campaign_name" extensions:"x-nullable"`
	CampaignID      *string    `json:"campaign_id" extensions:"x-nullable"`
	Reach           *string    `json:"reach" extensions:"x-nullable"`
	Impressions     *string    `json:"impressions" extensions:"x-nullable"`
	Frequency       *string    `json:"frequency" extensions:"x-nullable"`
	Clicks          *string    `json:"clicks" extensions:"x-nullable"`
	CPC             *string    `json:"cpc" extensions:"x-nullable"`
	Purchase        *string    `json:"purchase" extensions:"x-nullable"`
	CostPerPurchase *string    `json:"cost_per_purchase" extensions:"x-nullable"`
	ROAS            *string    `json:"roas" extensions:"x-nullable"`
	Reg             *string    `json:"reg" extensions:"x-nullable"`
	CostPerReg      *string    `json:"cost_per_reg" extensions:"x-nullable"`
	StartAt         *string    `json:"start_at" format:"date" extensions:"x-nullable"`
	EndAt           *string    `json:"end_at" format:"date" extensions:"x-nullable"`
	CreatedAt       *time.Time `json:"created_at" format:"date-time" extensions:"x-nullable"`
	UpdatedAt       *time.Time `json:"updated_at" format:"date-time" extensions:"x-nullable"`
}

type AccountAdvReportFilter struct {
	Code       string
	CampaignID string
	StartAt    string
	EndAt      string
	BeforeID   uint64
}
