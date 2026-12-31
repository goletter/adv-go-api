package cache_test

import (
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"adv/pkg/cache"
)

func newCache(t *testing.T) (cache.Cache, *miniredis.Miniredis) {
	t.Helper()
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { client.Close() })
	return cache.New(client, "test:"), server
}

func TestCache(t *testing.T) {
	c, server := newCache(t)
	ctx := t.Context()
	type item struct{ ID int }
	got := item{42}
	if hit, err := c.Get(ctx, "a", &got); err != nil || hit || got.ID != 42 {
		t.Fatalf("miss: %v %v %+v", hit, err, got)
	}
	if err := c.Set(ctx, "a", item{7}, time.Minute); err != nil {
		t.Fatal(err)
	}
	if !server.Exists("test:a") {
		t.Fatal("missing prefixed key")
	}
	if hit, err := c.Get(ctx, "a", &got); err != nil || !hit || got.ID != 7 {
		t.Fatalf("hit: %v %v %+v", hit, err, got)
	}
	if ok, err := c.Exists(ctx, "a"); err != nil || !ok {
		t.Fatalf("exists: %v %v", ok, err)
	}
	server.FastForward(time.Minute)
	if hit, err := c.Get(ctx, "a", &got); err != nil || hit {
		t.Fatalf("expired: %v %v", hit, err)
	}
	if err := c.Set(ctx, "a", false, 0); err != nil {
		t.Fatal(err)
	}
	server.FastForward(24 * time.Hour)
	value := true
	if hit, err := c.Get(ctx, "a", &value); err != nil || !hit || value {
		t.Fatalf("false value: %v %v %v", hit, err, value)
	}
	for range 2 {
		if err := c.Delete(ctx, "a"); err != nil {
			t.Fatal(err)
		}
	}
	if ok, err := c.Exists(ctx, "a"); err != nil || ok {
		t.Fatalf("deleted: %v %v", ok, err)
	}
}

func TestErrors(t *testing.T) {
	c, server := newCache(t)
	ctx := t.Context()
	if err := c.Set(ctx, "a", 1, -time.Second); !errors.Is(err, cache.ErrInvalidTTL) {
		t.Fatalf("negative TTL: %v", err)
	}
	if err := c.Set(ctx, "a", make(chan int), 0); err == nil {
		t.Fatal("expected encode error")
	}
	if err := server.Set("test:a", "{"); err != nil {
		t.Fatal(err)
	}
	var value int
	if hit, err := c.Get(ctx, "a", &value); err == nil || hit {
		t.Fatalf("invalid JSON: %v %v", hit, err)
	}
	server.SetError("ERR unavailable")
	if hit, err := c.Get(ctx, "b", &value); err == nil || hit {
		t.Fatalf("redis error: %v %v", hit, err)
	}
}

func TestDisabled(t *testing.T) {
	var c cache.Cache
	ctx := t.Context()
	if err := c.Set(ctx, "a", 1, 0); err != nil {
		t.Fatal(err)
	}
	var value int
	if hit, err := c.Get(ctx, "a", &value); err != nil || hit {
		t.Fatalf("get: %v %v", hit, err)
	}
	if ok, err := c.Exists(ctx, "a"); err != nil || ok {
		t.Fatalf("exists: %v %v", ok, err)
	}
	if err := c.Delete(ctx, "a"); err != nil {
		t.Fatal(err)
	}
}
