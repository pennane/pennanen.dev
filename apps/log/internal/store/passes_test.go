package store_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/rule"
)

func TestRulePassesRunOneAtATime(t *testing.T) {
	var preparing, mostAtOnce atomic.Int32
	s, _ := openStoreProposing(t, rule.Proposer{
		Source:  measuringSource,
		Propose: func(context.Context, record.Queryer) ([]rule.Proposal, error) { return nil, nil },
		Prepare: func(context.Context, record.Queryer, rule.Weighing) (rule.Prepared, error) {
			now := preparing.Add(1)
			for {
				most := mostAtOnce.Load()
				if now <= most || mostAtOnce.CompareAndSwap(most, now) {
					break
				}
			}
			time.Sleep(50 * time.Millisecond)
			preparing.Add(-1)
			return rule.Prepared{}, nil
		},
	})
	var passes sync.WaitGroup
	for range 3 {
		passes.Add(1)
		go func() {
			defer passes.Done()
			if err := s.ProposeAll(context.Background()); err != nil {
				t.Error(err)
			}
		}()
	}
	passes.Wait()
	if most := mostAtOnce.Load(); most != 1 {
		t.Errorf("%d passes prepared at once, want 1", most)
	}
}
