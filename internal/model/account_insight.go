// Package model 定义业务数据及查询条件。
package model

import "time"

// AccountInsight 对应 account_insights 表的一条报表记录。
type AccountInsight struct {
	ID      uint64     `json:"id" minimum:"0" format:"uint64" example:"100"`
	Name    string     `json:"name" example:"示例账户"`
	Code    string     `json:"code" example:"001"`
	Spend   string     `json:"spend" example:"12.30"` // 保留 DECIMAL(8,2) 的精度
	StartAt *time.Time `json:"start_at" format:"date-time" extensions:"x-nullable"`
	EndAt   *time.Time `json:"end_at" format:"date-time" extensions:"x-nullable"`
}

// AccountInsightFilter 仅在按 ID 翻页时指定 BeforeID。
type AccountInsightFilter struct {
	Code     string
	BeforeID uint64
}
