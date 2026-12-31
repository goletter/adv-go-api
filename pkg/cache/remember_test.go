package cache_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"adv/pkg/cache"
)

func TestRemember(t *testing.T) {
	c, server := newCache(t)
	ctx := t.Context()
	calls := 0
	type item struct{ ID int }
	read := func(want int) {
		t.Helper()
		var got item
		err := c.Remember(ctx, "job", time.Minute, &got, func(ctx context.Context) error {
			calls++
			got.ID = calls
			return nil
		})
		if err != nil || got.ID != want || calls != want {
			t.Fatalf("got %+v, calls %d, want %d, err %v", got, calls, want, err)
		}
	}
	read(1)
	server.FastForward(30 * time.Second)
	read(1)
	server.FastForward(30 * time.Second)
	read(2)
}

func TestRememberErrors(t *testing.T) {
	c, s := newCache(t)
	ctx := t.Context()
	var dst int
	failure := errors.New("load failed")
	err := c.Remember(ctx, "a", 0, &dst, func(context.Context) error { return failure })
	if !errors.Is(err, failure) || s.Exists("test:a") {
		t.Fatalf("failed load: %v", err)
	}
	unexpected := func(context.Context) error { t.Fatal("unexpected load"); return nil }
	if err := c.Remember(ctx, "a", -time.Second, &dst, unexpected); !errors.Is(err, cache.ErrInvalidTTL) {
		t.Fatal(err)
	}
	if err := c.Remember(ctx, "a", 0, (*int)(nil), unexpected); err == nil {
		t.Fatal("accepted nil pointer")
	}
	if err := c.Remember(ctx, "a", 0, &dst, nil); err == nil {
		t.Fatal("accepted nil loader")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := c.Remember(canceled, "a", 0, &dst, unexpected); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	s.SetError("ERR unavailable")
	if err := c.Remember(ctx, "a", 0, &dst, unexpected); err == nil {
		t.Fatal("expected read error")
	}
	s.SetError("")
	err = c.Remember(ctx, "a", 0, &dst, func(context.Context) error {
		dst = 42
		s.SetError("ERR unavailable")
		return nil
	})
	if err == nil || dst != 42 {
		t.Fatalf("write failure: dst=%d err=%v", dst, err)
	}
}

func TestRememberDisabled(t *testing.T) {
	var c cache.Cache
	var dst int
	for i := 1; i <= 2; i++ {
		err := c.Remember(t.Context(), "a", 0, &dst, func(context.Context) error { dst++; return nil })
		if err != nil || dst != i {
			t.Fatalf("dst=%d err=%v", dst, err)
		}
	}
}
