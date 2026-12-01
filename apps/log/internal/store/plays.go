package store

import (
	"context"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
)

const dayLength = 10

func (s *Store) PlayDays(ctx context.Context, itemIDs []int64) (map[int64][]string, error) {
	days := map[int64][]string{}
	err := forChunks(itemIDs, func(chunk []int64) error {
		args := append([]any{dayLength, record.SourceSpotify, record.SignalPlay}, int64sAsArgs(chunk)...)
		rows, err := s.db.QueryContext(ctx, `
			SELECT i.item_id, substr(o.observed_at, 1, ?) FROM item_identity i
			CROSS JOIN record_observation o
			  ON o.about_source = i.source AND o.about_external_id = i.external_id AND o.source = ? AND o.signal = ?
			WHERE i.item_id IN (`+placeholders(len(chunk))+`)
			ORDER BY i.item_id, o.observed_at`, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			var day string
			if err := rows.Scan(&id, &day); err != nil {
				return err
			}
			days[id] = append(days[id], day)
		}
		return rows.Err()
	})
	return days, err
}
