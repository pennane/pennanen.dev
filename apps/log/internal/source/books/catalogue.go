package books

import (
	"context"
	"time"
)

const (
	betweenRequests       = 400 * time.Millisecond
	failuresUntilGivingUp = 3
)

type catalogue struct {
	name         string
	wait         func(ctx context.Context, d time.Duration) error
	asked        int
	failedInARow int
}

func (c *catalogue) hasGivenUp() bool { return c.failedInARow >= failuresUntilGivingUp }

func (c *catalogue) ask(ctx context.Context, request func() error) error {
	if c.asked > 0 {
		if err := c.wait(ctx, betweenRequests); err != nil {
			return err
		}
	}
	c.asked++
	if err := request(); err != nil {
		c.failedInARow++
		return err
	}
	c.failedInARow = 0
	return nil
}

func waitFor(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
