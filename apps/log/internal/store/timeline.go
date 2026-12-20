package store

import (
	"context"
	"maps"
	"slices"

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
	w, err := s.weighing(ctx)
	if err != nil {
		return nil, err
	}
	listened, err := s.listened(ctx, w)
	if err != nil {
		return nil, err
	}
	ranked, err := s.timelineRanked(ctx, k)
	if err != nil {
		return nil, err
	}
	halfLife, weighed := w.HalfLives[k.Name]
	if !weighed {
		halfLife = k.DefaultListening.HalfLife()
	}
	built := timeline.Build(timeline.Input{
		Listening: listened.ByKind[k.Name],
		Every:     listened.Every,
		HalfLife:  halfLife,
		Now:       w.Now,
		Ranks:     eligibilityAmong(ranked),
	})
	items, err := s.timelineItems(ctx, built.Peaks)
	if err != nil {
		return nil, err
	}
	return &KindTimeline{Timeline: built, Items: items}, nil
}

func (s *Store) listened(ctx context.Context, w rule.Weighing) (rule.Listened, error) {
	i := slices.IndexFunc(s.proposers, func(p rule.Proposer) bool { return p.Listened != nil })
	if i < 0 {
		return rule.Listened{}, nil
	}
	return s.proposers[i].Listened(ctx, s.db, w.Now)
}

func (s *Store) timelineRanked(ctx context.Context, k kind.Kind) ([]int64, error) {
	shown, err := s.publicIDs(ctx, k.Name, Everything)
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
