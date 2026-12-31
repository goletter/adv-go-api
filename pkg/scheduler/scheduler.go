// Package scheduler runs recurring tasks on a wall-clock schedule.
package scheduler

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/robfig/cron/v3"
)

var parser = cron.NewParser(cron.SecondOptional | cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

type Schedule struct {
	plan cron.Schedule
	zone *time.Location
}

// Parse accepts five cron fields or six with seconds first.
func Parse(spec, timezone string) (Schedule, error) {
	if timezone == "" {
		return Schedule{}, errors.New("scheduler: timezone is required")
	}
	zone, err := time.LoadLocation(timezone)
	if err != nil {
		return Schedule{}, err
	}
	// Only the configured timezone may determine the schedule.
	if strings.Contains(spec, "=") {
		return Schedule{}, errors.New("scheduler: timezone prefixes are not supported")
	}
	plan, err := parser.Parse(spec)
	if err != nil {
		return Schedule{}, err
	}
	s := Schedule{plan: plan, zone: zone}
	if s.Next(time.Now()).IsZero() {
		return Schedule{}, errors.New("scheduler: no matching date in the next five years")
	}
	return s, nil
}

// Next returns the first matching time strictly after t in the configured zone.
func (s Schedule) Next(t time.Time) time.Time {
	return s.plan.Next(t.In(s.zone))
}

// Run blocks until cancellation. Calls are serial and missed ticks are skipped.
// The callback receives the scheduled instant, even when the timer wakes late.
func (s Schedule) Run(ctx context.Context, fn func(context.Context, time.Time)) {
	for ctx.Err() == nil {
		next := s.Next(time.Now())
		if next.IsZero() {
			return
		}
		timer := time.NewTimer(time.Until(next))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
			if ctx.Err() == nil {
				fn(ctx, next)
			}
		}
	}
}
