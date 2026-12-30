package model

import (
	"errors"
	"time"
)

var ErrDuplicateOrderNo = errors.New("需求单号已存在")

// AccountDemand 对应 account_demands。编号保留前导零，金额沿用数据库的整数单位。
type AccountDemand struct {
	ID            uint64     `json:"id"`
	BatchID       string     `json:"batch_id"`
	OrderNo       string     `json:"order_no"`
	Code          string     `json:"code"`
	Type          int8       `json:"type"`
	Step          int8       `json:"step"`
	Money         int64      `json:"money"`
	UserID        *string    `json:"user_id"`
	BizID         *string    `json:"biz_id"`
	TransactionID *string    `json:"transaction_id"`
	RetryCount    int8       `json:"retry_count"`
	Remark        *string    `json:"remark"`
	Status        int8       `json:"status"`
	CreatedAt     *time.Time `json:"created_at"`
	UpdatedAt     *time.Time `json:"updated_at"`
}

// AccountDemandWrite 只写入校验过的字段，区分未传、零值和显式 null。
type AccountDemandWrite struct {
	Values  AccountDemand
	Columns []string
}

type AccountDemandFilter struct {
	BatchID       string
	OrderNo       string
	Code          string
	UserID        string
	BizID         string
	TransactionID string
	Type          *int8
	Status        *int8
}
