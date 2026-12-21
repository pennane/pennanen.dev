package rule

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/timeline"
)

type TimelineScores map[string]timeline.Scores

type TimelineScoring struct {
	now       time.Time
	every     []time.Time
	weighings map[string]TimelineWeighing
	scored    TimelineScores
}

func (w Weighing) TimelineScoring(ctx context.Context, every []time.Time) (*TimelineScoring, error) {
	weighings, err := w.timelines(ctx)
	if err != nil {
		return nil, err
	}
	return &TimelineScoring{now: w.Now, every: every, weighings: weighings, scored: TimelineScores{}}, nil
}

func (s *TimelineScoring) Score(kindName string, listening func() timeline.Listening) {
	weighing, weighed := s.weighings[kindName]
	if !weighed {
		return
	}
	s.scored[kindName] = timeline.Score(timeline.ScoreInput{
		Listening:  listening(),
		Every:      s.every,
		HalfLife:   weighing.HalfLife,
		Now:        s.now,
		Candidates: weighing.Candidates,
	})
}

func (s *TimelineScoring) Scored() TimelineScores {
	return s.scored
}

func storeTimelineScores(ctx context.Context, q record.Queryer, scored TimelineScores) error {
	for _, kindName := range slices.Sorted(maps.Keys(scored)) {
		if err := replaceTimelineScores(ctx, q, kindName, scored[kindName]); err != nil {
			return err
		}
	}
	return nil
}

func replaceTimelineScores(ctx context.Context, q record.Queryer, kindName string, scores timeline.Scores) error {
	for _, table := range []string{"timeline_month", "timeline_year", "timeline_peak"} {
		if _, err := q.ExecContext(ctx, `DELETE FROM `+table+` WHERE kind = ?`, kindName); err != nil {
			return err
		}
	}
	for _, m := range scores.Months {
		if err := storeScored(ctx, q, `INSERT INTO timeline_month (kind, at, quietness, scored) VALUES (?, ?, ?, ?)`, m.Scored, kindName, m.At, m.Quiet); err != nil {
			return err
		}
	}
	for _, y := range scores.Years {
		if err := storeScored(ctx, q, `INSERT INTO timeline_year (kind, year, scored) VALUES (?, ?, ?)`, y.Scored, kindName, y.Year); err != nil {
			return err
		}
	}
	for _, itemID := range slices.Sorted(maps.Keys(scores.Peaks)) {
		if _, err := q.ExecContext(ctx, `INSERT INTO timeline_peak (kind, item_id, at) VALUES (?, ?, ?)`, kindName, itemID, scores.Peaks[itemID]); err != nil {
			return err
		}
	}
	return nil
}

func storeScored(ctx context.Context, q record.Queryer, insert string, scored []timeline.Scored, args ...any) error {
	packed, err := json.Marshal(slices.Concat([]timeline.Scored{}, scored))
	if err != nil {
		return err
	}
	_, err = q.ExecContext(ctx, insert, append(args, string(packed))...)
	return err
}
