package cache_test

import (
	"slices"
	"testing"

	"adv/pkg/cache"
)

func TestList(t *testing.T) {
	c, s := newCache(t)
	ctx := t.Context()
	type item struct{ ID int }
	if n, err := c.RPush(ctx, "jobs", item{1}, item{2}); err != nil || n != 2 {
		t.Fatalf("batch: %d %v", n, err)
	}
	if n, err := c.RPush(ctx, "jobs", item{3}); err != nil || n != 3 {
		t.Fatalf("append: %d %v", n, err)
	}
	if !s.Exists("test:jobs") {
		t.Fatal("missing prefixed key")
	}
	for _, tc := range []struct {
		start, stop int64
		want        []item
	}{
		{0, -1, []item{{1}, {2}, {3}}},
		{0, 1, []item{{1}, {2}}},
		{-2, -1, []item{{2}, {3}}},
		{4, 5, []item{}},
	} {
		got := []item{{99}}
		if err := c.LRange(ctx, "jobs", tc.start, tc.stop, &got); err != nil || !slices.Equal(got, tc.want) {
			t.Fatalf("range %d..%d: %v %v", tc.start, tc.stop, got, err)
		}
	}
}

func TestListErrors(t *testing.T) {
	c, _ := newCache(t)
	ctx := t.Context()
	if _, err := c.RPush(ctx, "a"); err == nil {
		t.Fatal("accepted empty batch")
	}
	if _, err := c.RPush(ctx, "a", 1, make(chan int)); err == nil {
		t.Fatal("expected encoding error")
	}
	if ok, err := c.Exists(ctx, "a"); err != nil || ok {
		t.Fatalf("partial write: %v %v", ok, err)
	}
	if _, err := c.RPush(ctx, "a", 1, "two"); err != nil {
		t.Fatal(err)
	}
	got := []int{42}
	if err := c.LRange(ctx, "a", 0, -1, &got); err == nil || !slices.Equal(got, []int{42}) {
		t.Fatalf("decode: %v %v", got, err)
	}
	for _, dst := range []any{nil, (*[]int)(nil), got, new(int)} {
		if err := c.LRange(ctx, "a", 0, -1, dst); err == nil {
			t.Fatalf("accepted %T", dst)
		}
	}
	if err := c.Set(ctx, "str", "text", 0); err != nil {
		t.Fatal(err)
	}
	if err := c.LRange(ctx, "str", 0, -1, &got); err == nil {
		t.Fatal("expected Redis type error")
	}
}

func TestEmptyList(t *testing.T) {
	c, _ := newCache(t)
	ctx := t.Context()
	var disabled cache.Cache
	if n, err := disabled.RPush(ctx, "a", 1); err != nil || n != 0 {
		t.Fatalf("disabled: %d %v", n, err)
	}
	for _, store := range []cache.Cache{disabled, c} {
		got := []int{1}
		if err := store.LRange(ctx, "a", 0, -1, &got); err != nil || got == nil || len(got) != 0 {
			t.Fatalf("empty: %v %v", got, err)
		}
	}
}
