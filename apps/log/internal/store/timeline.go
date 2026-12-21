package store

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/rule"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/timeline"
)

type TimelineItem struct {
	Slug  string `json:"slug"`
	Title string `json:"title"`
	Peak  string `json:"peak"`
}

type KindTimeline struct {
	timeline.Timeline
	Items map[int64]TimelineItem `json:"items"`
}

func (s *Store) Timeline(ctx context.Context, kindName string) (*KindTimeline, error) {
	return s.timelines.get(kindName, func() (*KindTimeline, error) { return s.readTimeline(ctx, kindName) })
}

func (s *Store) readTimeline(ctx context.Context, kindName string) (*KindTimeline, error) {
	k, known := kind.Get(kindName)
	if !known || k.DefaultListening == nil {
		return nil, nil
	}
	scores, stored, err := s.timelineScores(ctx, k.Name)
	if err != nil || stored == timelineNotScored {
		return nil, err
	}
	ranked, err := s.timelineRanked(ctx, k)
	if err != nil {
		return nil, err
	}
	built := timeline.Rank(scores, eligibilityAmong(ranked))
	items, err := s.timelineItems(ctx, built.Peaks)
	if err != nil {
		return nil, err
	}
	return &KindTimeline{Timeline: built, Items: items}, nil
}

type timelineStored int

const (
	timelineNotScored timelineStored = iota
	timelineScored
)

func (s *Store) timelineScores(ctx context.Context, kindName string) (timeline.Scores, timelineStored, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return timeline.Scores{}, timelineNotScored, err
	}
	defer tx.Rollback()
	return storedTimelineScores(ctx, tx, kindName)
}

func storedTimelineScores(ctx context.Context, q record.Queryer, kindName string) (timeline.Scores, timelineStored, error) {
	scores := timeline.Scores{Months: []timeline.MonthScores{}, Years: []timeline.YearScores{}}
	rows, err := q.QueryContext(ctx, `SELECT at, quietness, scored FROM timeline_month WHERE kind = ? ORDER BY at`, kindName)
	if err != nil {
		return scores, timelineNotScored, err
	}
	defer rows.Close()
	for rows.Next() {
		var m timeline.MonthScores
		var packed []byte
		if err := rows.Scan(&m.At, &m.Quiet, &packed); err != nil {
			return scores, timelineNotScored, err
		}
		if err := json.Unmarshal(packed, &m.Scored); err != nil {
			return scores, timelineNotScored, err
		}
		scores.Months = append(scores.Months, m)
	}
	if err := rows.Err(); err != nil || len(scores.Months) == 0 {
		return scores, timelineNotScored, err
	}
	years, err := q.QueryContext(ctx, `SELECT year, scored FROM timeline_year WHERE kind = ? ORDER BY year`, kindName)
	if err != nil {
		return scores, timelineNotScored, err
	}
	defer years.Close()
	for years.Next() {
		var y timeline.YearScores
		var packed []byte
		if err := years.Scan(&y.Year, &packed); err != nil {
			return scores, timelineNotScored, err
		}
		if err := json.Unmarshal(packed, &y.Scored); err != nil {
			return scores, timelineNotScored, err
		}
		scores.Years = append(scores.Years, y)
	}
	if err := years.Err(); err != nil {
		return scores, timelineNotScored, err
	}
	scores.Peaks, err = timelinePeaks(ctx, q, kindName)
	return scores, timelineScored, err
}

func timelinePeaks(ctx context.Context, q record.Queryer, kindName string) (map[int64]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT item_id, at FROM timeline_peak WHERE kind = ?`, kindName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	peaks := map[int64]string{}
	for rows.Next() {
		var itemID int64
		var at string
		if err := rows.Scan(&itemID, &at); err != nil {
			return nil, err
		}
		peaks[itemID] = at
	}
	return peaks, rows.Err()
}

func (s *Store) timelineWeighings(ctx context.Context, halfLives map[string]time.Duration) (map[string]rule.TimelineWeighing, error) {
	weighings := map[string]rule.TimelineWeighing{}
	for _, k := range kind.All() {
		if k.DefaultListening == nil {
			continue
		}
		ranked, err := s.timelineRanked(ctx, k)
		if err != nil {
			return nil, err
		}
		halfLife, weighed := halfLives[k.Name]
		if !weighed {
			halfLife = k.DefaultListening.HalfLife()
		}
		weighings[k.Name] = rule.TimelineWeighing{HalfLife: halfLife, Candidates: eligibilityAmong(ranked)}
	}
	return weighings, nil
}

func (s *Store) timelineRanked(ctx context.Context, k kind.Kind) ([]int64, error) {
	shown, err := s.publicIDs(ctx, k.Name, Listed)
	if err != nil {
		return nil, err
	}
	if k.Listing != kind.ListedWhenHeardThrough {
		return shown, nil
	}
	heardThrough, err := s.itemIDs(ctx, `
		SELECT i.id FROM item i
		WHERE i.kind = ? AND `+verdictOfItem(kind.FieldAlbumType)+` = ? AND `+measuredOfItem(kind.FieldHeardShare)+` >= ?`,
		k.Name, kind.AlbumTypeAlbum, kind.HeardThroughShare)
	if err != nil {
		return nil, err
	}
	return keptOf(shown, heardThrough), nil
}

func eligibilityAmong(ranked []int64) func(int64) timeline.Eligibility {
	ranks := make(map[int64]struct{}, len(ranked))
	for _, id := range ranked {
		ranks[id] = struct{}{}
	}
	return func(itemID int64) timeline.Eligibility {
		if _, ranking := ranks[itemID]; ranking {
			return timeline.Ranked
		}
		return timeline.Unranked
	}
}

func (s *Store) timelineItems(ctx context.Context, peaks map[int64]string) (map[int64]TimelineItem, error) {
	items := map[int64]TimelineItem{}
	err := forChunks(slices.Sorted(maps.Keys(peaks)), func(chunk []int64) error {
		rows, err := s.db.QueryContext(ctx, `
			SELECT i.id, i.slug, coalesce(`+verdictOfItem(kind.FieldTitle)+`, i.slug) FROM item i
			WHERE i.id IN (`+placeholders(len(chunk))+`)`, int64sAsArgs(chunk)...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			var item TimelineItem
			if err := rows.Scan(&id, &item.Slug, &item.Title); err != nil {
				return err
			}
			item.Peak = peaks[id]
			items[id] = item
		}
		return rows.Err()
	})
	return items, err
}
