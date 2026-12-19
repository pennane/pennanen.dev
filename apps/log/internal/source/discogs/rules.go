package discogs

import (
	"context"
	"slices"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/rule"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

const RuleDiscogs = "discogs"

var Proposer = rule.Proposer{Source: record.SourceDiscogs, Propose: loadAndPropose, Measure: measureCopies}

func loadAndPropose(ctx context.Context, q record.Queryer) ([]rule.Proposal, error) {
	owned, err := copiesOfAlbums(ctx, q)
	if err != nil {
		return nil, err
	}
	artists, err := copiesOfArtists(ctx, q)
	if err != nil {
		return nil, err
	}
	var proposals []rule.Proposal
	for _, itemID := range slices.Sorted(keysOf(owned, artists)) {
		proposals = append(proposals, rule.Proposal{
			ItemID: itemID, Rule: RuleDiscogs, Subject: rule.SubjectEntry, Value: rule.EntryLogged, Strength: rule.Applying,
		})
	}
	return proposals, nil
}

func keysOf(maps ...map[int64]int64) func(yield func(int64) bool) {
	return func(yield func(int64) bool) {
		seen := map[int64]struct{}{}
		for _, m := range maps {
			for itemID := range m {
				if _, done := seen[itemID]; done {
					continue
				}
				seen[itemID] = struct{}{}
				if !yield(itemID) {
					return
				}
			}
		}
	}
}

func measureCopies(ctx context.Context, q record.Queryer, _ rule.Weighing) ([]rule.Measure, error) {
	albums, err := copiesOfAlbums(ctx, q)
	if err != nil {
		return nil, err
	}
	artists, err := copiesOfArtists(ctx, q)
	if err != nil {
		return nil, err
	}
	var measures []rule.Measure
	for _, itemID := range slices.Sorted(keysOf(albums, artists)) {
		value := albums[itemID] + artists[itemID]
		measures = append(measures, rule.Measure{ItemID: itemID, Field: kind.FieldCopies, Value: value})
	}
	return measures, nil
}

func copiesOfAlbums(ctx context.Context, q record.Queryer) (map[int64]int64, error) {
	return countsBy(ctx, q, `
		SELECT item_id, COUNT(*) FROM claim WHERE source = ? GROUP BY item_id`, record.SourceDiscogsTake)
}

func copiesOfArtists(ctx context.Context, q record.Queryer) (map[int64]int64, error) {
	return countsBy(ctx, q, `
		SELECT r.to_id, COUNT(*)
		FROM relation r JOIN claim c ON c.item_id = r.from_id AND c.source = ?
		WHERE r.type = ?
		GROUP BY r.to_id`, record.SourceDiscogsTake, kind.LinkBy)
}

func countsBy(ctx context.Context, q record.Queryer, query string, args ...any) (map[int64]int64, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := map[int64]int64{}
	for rows.Next() {
		var itemID, count int64
		if err := rows.Scan(&itemID, &count); err != nil {
			return nil, err
		}
		counts[itemID] = count
	}
	return counts, rows.Err()
}
