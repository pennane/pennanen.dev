package jobs

import (
	"context"
	"log/slog"
	"time"
)

type Job struct {
	Name string
	Run  func(ctx context.Context) error
}

func RunDaily(ctx context.Context, hour, minute int, jobs []Job) {
	for {
		wait := time.Until(nextOccurrence(time.Now(), hour, minute))
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		runAll(ctx, "daily", jobs)
	}
}

func RunWeekly(ctx context.Context, day time.Weekday, hour, minute int, jobs []Job) {
	for {
		wait := time.Until(nextWeekly(time.Now(), day, hour, minute))
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		runAll(ctx, "weekly", jobs)
	}
}

func RunEvery(ctx context.Context, interval time.Duration, jobs []Job) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
		runAll(ctx, "recurring", jobs)
	}
}

func runAll(ctx context.Context, rhythm string, jobs []Job) {
	for _, job := range jobs {
		started := time.Now()
		if err := job.Run(ctx); err != nil {
			slog.Error(rhythm+" job failed", "job", job.Name, "err", err)
			continue
		}
		slog.Info(rhythm+" job done", "job", job.Name, "took", time.Since(started).Round(time.Second))
	}
}

func nextOccurrence(from time.Time, hour, minute int) time.Time {
	next := time.Date(from.Year(), from.Month(), from.Day(), hour, minute, 0, 0, from.Location())
	if !next.After(from) {
		next = next.AddDate(0, 0, 1)
	}
	return next
}

func nextWeekly(from time.Time, day time.Weekday, hour, minute int) time.Time {
	next := nextOccurrence(from, hour, minute)
	daysAhead := (int(day) - int(next.Weekday()) + 7) % 7
	return next.AddDate(0, 0, daysAhead)
}
