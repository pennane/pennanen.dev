package store

import (
	"context"
	"database/sql"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
)

func (s *Store) PartsOf(ctx context.Context, wholeID int64) ([]int64, error) {
	return s.itemIDs(ctx, `SELECT part_id FROM part WHERE whole_id = ? ORDER BY position`, wholeID)
}

func (s *Store) LoggedIdentitiesNotDismissed(ctx context.Context, kindName, source string) ([]record.Identity, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.source, c.external_id FROM claim c
		JOIN shown_entry e ON e.item_id = c.item_id JOIN item i ON i.id = e.item_id
		WHERE i.kind = ? AND c.source = ? ORDER BY c.external_id`, kindName, source)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []record.Identity{}
	for rows.Next() {
		var id record.Identity
		if err := rows.Scan(&id.Source, &id.ExternalID); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) WholesOf(ctx context.Context, partID int64) ([]int64, error) {
	return s.itemIDs(ctx, `SELECT whole_id FROM part WHERE part_id = ? ORDER BY whole_id`, partID)
}

func (s *Store) PlayedReleases(ctx context.Context, leftOutType string) ([]record.Identity, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT source, external_id FROM record_claim
		WHERE source = ? AND coalesce(json_extract(data, '$.album_type'), '') != ?
		  AND external_id IN (
		    SELECT json_extract(data, '$.albumId') FROM record_observation
		    WHERE source = ? AND signal = ? AND about_source = ?)
		ORDER BY external_id`,
		record.SourceSpotifyAlbum, leftOutType, record.SourceSpotify, record.SignalPlay, record.SourceSpotifyTrackID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []record.Identity{}
	for rows.Next() {
		var id record.Identity
		if err := rows.Scan(&id.Source, &id.ExternalID); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

type TracklistEntry struct {
	SpotifyID string
	Title     string
	Duration  *int64
	ItemID    *int64
}

func (s *Store) TracklistOf(ctx context.Context, albumID int64) ([]TracklistEntry, error) {
	return s.tracklist(ctx, `
		WITH listed AS (
		  SELECT r.reading FROM item_identity i
		  JOIN record_reading r ON r.source = i.source AND r.external_id = i.external_id
		  WHERE i.item_id = ? AND i.source = ? AND json_type(r.reading, '$.tracklist') = 'array'
		  ORDER BY json_array_length(r.reading, '$.tracklist') DESC LIMIT 1)`, albumID, record.SourceSpotifyAlbum)
}

func (s *Store) tracklist(ctx context.Context, listed string, args ...any) ([]TracklistEntry, error) {
	rows, err := s.db.QueryContext(ctx, listed+`
		SELECT json_extract(t.value, '$.spotify_id'), coalesce(json_extract(t.value, '$.title'), ''),
		       json_extract(t.value, '$.duration'), known.item_id
		FROM listed, json_each(listed.reading, '$.tracklist') t
		LEFT JOIN item_identity known ON known.source = ? AND known.external_id = json_extract(t.value, '$.spotify_id')
		ORDER BY t.key`, append(args, record.SourceSpotifyTrackID)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tracklist := []TracklistEntry{}
	for rows.Next() {
		var entry TracklistEntry
		var duration, itemID sql.NullInt64
		if err := rows.Scan(&entry.SpotifyID, &entry.Title, &duration, &itemID); err != nil {
			return nil, err
		}
		if duration.Valid {
			entry.Duration = &duration.Int64
		}
		if itemID.Valid {
			entry.ItemID = &itemID.Int64
		}
		tracklist = append(tracklist, entry)
	}
	return tracklist, rows.Err()
}
