package model

import (
	"errors"
	"time"
)

var ErrDuplicateOrderNo = errors.New("需求单号已存在")

// AccountDemand 对应 account_demands。编号保留前导零，金额沿用数据库的整数单位。
type AccountDemand struct {
	ID            uint64     `json:"id" minimum:"1" format:"uint64" example:"42" readonly:"true"`
	BatchID       string     `json:"batch_id" maxLength:"100" example:"0"`                      // 批次编号
	OrderNo       string     `json:"order_no" minLength:"1" maxLength:"100" example:"DEMO-001"` // 唯一需求单号
	Code          string     `json:"code" minLength:"1" maxLength:"100" example:"001"`          // 账户 ID，保留前导零。
	Type          int8       `json:"type" enums:"2,3,4,6,7" example:"2"`                        // 2 充值、3 减款、4 清零、6 绑定、7 解绑。
	Step          int8       `json:"step" minimum:"0" maximum:"127"`                            // 处理步骤
	Money         int64      `json:"money" format:"int64" example:"1200"`                       // 沿用数据库整数单位
	UserID        *string    `json:"user_id" maxLength:"100" extensions:"x-nullable"`           // FB 个号 ID
	BizID         *string    `json:"biz_id" maxLength:"100" extensions:"x-nullable"`            // 发送方单号
	TransactionID *string    `json:"transaction_id" maxLength:"100" extensions:"x-nullable"`    // 第三方单号
	RetryCount    int8       `json:"retry_count" minimum:"0" maximum:"127"`                     // 重试次数
	Remark        *string    `json:"remark" maxLength:"500" extensions:"x-nullable"`            // 备注
	Status        int8       `json:"status" enums:"0,1,2,3"`                                    // 0 待处理、1 处理中、2 成功、3 失败。
	CreatedAt     *time.Time `json:"created_at" format:"date-time" readonly:"true" extensions:"x-nullable"`
	UpdatedAt     *time.Time `json:"updated_at" format:"date-time" readonly:"true" extensions:"x-nullable"`
}

// AccountDemandWrite 只写入校验过的字段，区分未传、零值和显式 null。
type AccountDemandWrite struct {
	Values  AccountDemand
	Columns []string
}

type AccountDemandFilter struct {
	BatchID       string `json:"batch_id" maxLength:"100" validate:"optional"`       // 批次编号
	OrderNo       string `json:"order_no" maxLength:"100" validate:"optional"`       // 需求单号
	Code          string `json:"code" maxLength:"100" validate:"optional"`           // 账户 ID，保留前导零。
	UserID        string `json:"user_id" maxLength:"100" validate:"optional"`        // FB 个号 ID
	BizID         string `json:"biz_id" maxLength:"100" validate:"optional"`         // 发送方单号
	TransactionID string `json:"transaction_id" maxLength:"100" validate:"optional"` // 第三方单号
	Type          *int8  `json:"type" enums:"2,3,4,6,7" validate:"optional"`         // 2 充值、3 减款、4 清零、6 绑定、7 解绑。
	Status        *int8  `json:"status" enums:"0,1,2,3" validate:"optional"`         // 0 待处理、1 处理中、2 成功、3 失败。
}
