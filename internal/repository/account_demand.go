package repository

import (
	"context"
	"errors"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"

	"adv/internal/model"
)

type AccountDemand struct {
	db *gorm.DB
}

func NewAccountDemand(db *gorm.DB) *AccountDemand {
	return &AccountDemand{db: db}
}

func (r *AccountDemand) query(ctx context.Context, filter model.AccountDemandFilter) *gorm.DB {
	return r.db.WithContext(ctx).Model(&model.AccountDemand{}).Where(&filter)
}

func (r *AccountDemand) Count(ctx context.Context, filter model.AccountDemandFilter) (int64, error) {
	var total int64
	err := r.query(ctx, filter).Count(&total).Error
	return total, err
}

func (r *AccountDemand) List(ctx context.Context, filter model.AccountDemandFilter, offset, limit int) ([]model.AccountDemand, error) {
	var rows []model.AccountDemand
	err := r.query(ctx, filter).Order("id DESC").Offset(offset).Limit(limit).Find(&rows).Error
	return rows, err
}

func (r *AccountDemand) FindByID(ctx context.Context, id uint64) (*model.AccountDemand, error) {
	return findDemand(r.db.WithContext(ctx), id)
}

func findDemand(db *gorm.DB, id uint64) (*model.AccountDemand, error) {
	var row model.AccountDemand
	err := db.Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (r *AccountDemand) Create(ctx context.Context, input model.AccountDemandWrite) (*model.AccountDemand, error) {
	return r.write(ctx, func(tx *gorm.DB) (uint64, error) {
		// 未指定的列由表默认值填充，创建和更新时间由 GORM 生成。
		err := tx.Select(append(input.Columns, "created_at", "updated_at")).Create(&input.Values).Error
		return input.Values.ID, err
	})
}

func (r *AccountDemand) Update(ctx context.Context, id uint64, input model.AccountDemandWrite) (*model.AccountDemand, error) {
	return r.write(ctx, func(tx *gorm.DB) (uint64, error) {
		err := tx.Model(&model.AccountDemand{}).Where("id = ?", id).
			Select(append(input.Columns, "updated_at")).Updates(&input.Values).Error
		return id, err
	})
}

// 同一事务内回读实际保存的记录。即便 MySQL 返回受影响行数为 0，也能区分值未变和记录不存在。
func (r *AccountDemand) write(ctx context.Context, save func(*gorm.DB) (uint64, error)) (*model.AccountDemand, error) {
	var row *model.AccountDemand
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		id, err := save(tx)
		if err != nil {
			return err
		}
		row, err = findDemand(tx, id)
		return err
	})
	var dbErr *mysql.MySQLError
	if errors.As(err, &dbErr) && dbErr.Number == 1062 {
		return nil, model.ErrDuplicateOrderNo
	}
	return row, err
}

func (r *AccountDemand) Delete(ctx context.Context, id uint64) (bool, error) {
	result := r.db.WithContext(ctx).Where("id = ?", id).Delete(&model.AccountDemand{})
	return result.RowsAffected > 0, result.Error
}
