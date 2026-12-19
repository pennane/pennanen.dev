package store

import (
	"context"
	"database/sql"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
)

const yearDigits = 4

type Edition struct {
	Title  string `json:"title"`
	Year   string `json:"year,omitempty"`
	Tracks int64  `json:"tracks,omitempty"`
	Link   string `json:"link"`
}

func (s *Store) EditionsOf(ctx context.Context, itemID int64) ([]Edition, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT coalesce(json_extract(t.reading, '$.edition'), json_extract(t.reading, '$.title'), ''),
			substr(coalesce(json_extract(t.reading, '$.released'), ''), 1, ?),
			json_extract(t.reading, '$.tracks'),
			min(coalesce(json_extract(t.reading, '$.link'), ''))
		FROM item_identity i
		JOIN record_reading t ON t.source = i.source AND t.external_id = i.external_id
		WHERE i.item_id = ? AND i.source = ?
		GROUP BY 1, 2, 3
		ORDER BY 2, 1, 4`,
		yearDigits, itemID, record.SourceSpotifyAlbum)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	editions := []Edition{}
	for rows.Next() {
		var edition Edition
		var tracks sql.NullInt64
		if err := rows.Scan(&edition.Title, &edition.Year, &tracks, &edition.Link); err != nil {
			return nil, err
		}
		edition.Tracks = tracks.Int64
		editions = append(editions, edition)
	}
	return editions, rows.Err()
}
