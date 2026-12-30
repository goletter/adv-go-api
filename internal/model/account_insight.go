// Package model 定义业务数据及查询条件。
package model

import "time"

// AccountInsight 对应 account_insights 表的一条报表记录。
type AccountInsight struct {
	ID      uint64     `json:"id"`
	Name    string     `json:"name"`
	Code    string     `json:"code"`
	Spend   string     `json:"spend"` // 保留 DECIMAL(8,2) 的精度
	StartAt *time.Time `json:"start_at"`
	EndAt   *time.Time `json:"end_at"`
}

// AccountInsightFilter 仅在按 ID 翻页时指定 BeforeID。
type AccountInsightFilter struct {
	Code     string
	BeforeID uint64
}
