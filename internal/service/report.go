package service

import (
	"context"
	"errors"
)

// walkReport 以每批最后一条记录的 ID 为下一批的排他上界。
func walkReport[T any](ctx context.Context, fetch func(uint64, int) ([]T, error), id func(T) uint64, visit func(T) error) error {
	const batchSize = 5000
	var before uint64
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		rows, err := fetch(before, batchSize)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := visit(row); err != nil {
				return err
			}
		}
		if len(rows) < batchSize {
			return nil
		}
		next := id(rows[len(rows)-1])
		if next == 0 {
			return nil
		}
		if before != 0 && next >= before {
			return errors.New("报表查询游标未递减")
		}
		before = next
	}
}
