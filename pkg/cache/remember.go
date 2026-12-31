package cache

import (
	"context"
	"errors"
	"reflect"
	"time"
)

// Remember reads key into dst. On a miss, load must populate dst before
// returning nil. Only successful loads are cached. A disabled cache always
// calls load. Concurrent misses may call load independently.
func (c Cache) Remember(ctx context.Context, key string, ttl time.Duration, dst any, load func(context.Context) error) error {
	if ttl < 0 {
		return ErrInvalidTTL
	}
	v := reflect.ValueOf(dst)
	if v.Kind() != reflect.Pointer || v.IsNil() {
		return errors.New("cache: Remember requires a non-nil destination pointer")
	}
	if load == nil {
		return errors.New("cache: Remember requires a loader")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	hit, err := c.Get(ctx, key, dst)
	if err != nil || hit {
		return err
	}
	if err := load(ctx); err != nil {
		return err
	}
	return c.Set(ctx, key, dst, ttl)
}
