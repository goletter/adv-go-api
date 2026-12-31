package scheduler

import (
	"context"
	"testing"
	"testing/synctest"
	"time"
)

func TestNext(t *testing.T) {
	start := time.Date(2026, 1, 1, 23, 59, 55, 0, time.UTC)
	for spec, delay := range map[string]time.Duration{
		"0 8 * * *":     5 * time.Second,
		"*/3 * * * * *": 2 * time.Second,
	} {
		s, err := Parse(spec, "Asia/Shanghai")
		if err != nil {
			t.Fatal(err)
		}
		if next := s.Next(start); !next.Equal(start.Add(delay)) {
			t.Errorf("%s: next = %v, want %v", spec, next, start.Add(delay))
		}
	}
	for _, spec := range []string{"", "TZ=UTC", "61 * * * *", "0 0 31 2 *"} {
		if _, err := Parse(spec, "UTC"); err == nil {
			t.Errorf("accepted invalid schedule %q", spec)
		}
	}
}

func TestRunSkipsMissedTicksAndStops(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, err := Parse("* * * * * *", "UTC")
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		start := time.Now()
		var calls []time.Time
		go s.Run(ctx, func(ctx context.Context, at time.Time) {
			calls = append(calls, at)
			select {
			case <-ctx.Done():
			case <-time.After(2500 * time.Millisecond):
			}
		})
		time.Sleep(4500 * time.Millisecond)
		cancel()
		time.Sleep(10 * time.Second)
		synctest.Wait()
		if len(calls) != 2 || !calls[0].Equal(start.Add(time.Second)) || !calls[1].Equal(start.Add(4*time.Second)) {
			t.Fatalf("unexpected calls: %v", calls)
		}
	})
}
