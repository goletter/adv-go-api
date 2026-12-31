package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
)

// RPush appends JSON values in order and returns the new list length.
// A disabled cache returns (0, nil).
func (c Cache) RPush(ctx context.Context, key string, values ...any) (int64, error) {
	if len(values) == 0 {
		return 0, errors.New("cache: RPush requires at least one value")
	}
	if c.client == nil {
		return 0, nil
	}
	// Encode the whole batch before issuing a single RPUSH.
	args := make([]any, len(values))
	for i, v := range values {
		data, err := json.Marshal(v)
		if err != nil {
			return 0, fmt.Errorf("cache: encode value %d: %w", i, err)
		}
		args[i] = data
	}
	return c.client.RPush(ctx, c.prefix+key, args...).Result()
}

// LRange decodes the inclusive Redis range into a slice pointer.
// Negative indexes count from the tail. Missing keys, empty ranges and
// disabled caches produce an empty slice. Errors leave dst unchanged.
func (c Cache) LRange(ctx context.Context, key string, start, stop int64, dst any) error {
	target := reflect.ValueOf(dst)
	if target.Kind() != reflect.Pointer || target.Elem().Kind() != reflect.Slice {
		return errors.New("cache: LRange requires a non-nil pointer to a slice")
	}
	slice := target.Elem()
	var items []string
	if c.client != nil {
		var err error
		items, err = c.client.LRange(ctx, c.prefix+key, start, stop).Result()
		if err != nil {
			return err
		}
	}
	result := reflect.MakeSlice(slice.Type(), len(items), len(items))
	for i, item := range items {
		if err := json.Unmarshal([]byte(item), result.Index(i).Addr().Interface()); err != nil {
			return fmt.Errorf("cache: decode range item %d: %w", i, err)
		}
	}
	slice.Set(result)
	return nil
}
