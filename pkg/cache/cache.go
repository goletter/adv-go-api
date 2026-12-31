// Package cache provides a JSON cache backed by a shared Redis client.
package cache

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

var ErrInvalidTTL = errors.New("cache: TTL must not be negative")

// Cache is safe for concurrent use. Its zero value disables caching.
type Cache struct {
	client *redis.Client
	prefix string
}

// New uses prefix verbatim for every key. The caller owns the client.
// A nil client disables caching.
func New(client *redis.Client, prefix string) Cache {
	return Cache{client: client, prefix: prefix}
}

// Get decodes a hit into dst, which must be a non-nil pointer.
// Missing keys and disabled caches return (false, nil) without changing dst.
func (c Cache) Get(ctx context.Context, key string, dst any) (bool, error) {
	if c.client == nil {
		return false, nil
	}
	data, err := c.client.Get(ctx, c.prefix+key).Bytes()
	if errors.Is(err, redis.Nil) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal(data, dst); err != nil {
		return false, err
	}
	return true, nil
}

// Set stores value as JSON. A zero TTL keeps it until explicitly deleted or evicted.
func (c Cache) Set(ctx context.Context, key string, value any, ttl time.Duration) error {
	if ttl < 0 {
		return ErrInvalidTTL
	}
	if c.client == nil {
		return nil
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return c.client.Set(ctx, c.prefix+key, data, ttl).Err()
}

// Exists reports whether the key is present without decoding its value.
func (c Cache) Exists(ctx context.Context, key string) (bool, error) {
	if c.client == nil {
		return false, nil
	}
	n, err := c.client.Exists(ctx, c.prefix+key).Result()
	return n > 0, err
}

// Delete removes a key. Deleting a missing key succeeds.
func (c Cache) Delete(ctx context.Context, key string) error {
	if c.client == nil {
		return nil
	}
	return c.client.Del(ctx, c.prefix+key).Err()
}
