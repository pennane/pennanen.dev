package store

import (
	"cmp"
	"context"
	"database/sql"
	"slices"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
)

const yearDigits = 4

type Edition struct {
	Title     string
	Year      string
	Tracks    int64
	Link      string
	Plays     int64
	Tracklist []TracklistEntry
	albumIDs  []string
}

type editionLook struct {
	title, year string
	tracks      int64
}

func (s *Store) EditionsOf(ctx context.Context, itemID int64) ([]Edition, error) {
	editions, err := s.lookAlikeEditionsOf(ctx, itemID)
	if err != nil {
		return nil, err
	}
	for i := range editions {
		if editions[i].Tracklist, err = s.tracklistOfEdition(ctx, editions[i].albumIDs[0]); err != nil {
			return nil, err
		}
		if editions[i].Plays, err = s.playsOnEditions(ctx, editions[i].albumIDs); err != nil {
			return nil, err
		}
	}
	slices.SortStableFunc(editions, defaultFirst)
	return editions, nil
}

func defaultFirst(a, b Edition) int {
	return cmp.Or(cmp.Compare(b.Plays, a.Plays), cmp.Compare(a.Year, b.Year), cmp.Compare(a.Tracks, b.Tracks))
}

func (s *Store) lookAlikeEditionsOf(ctx context.Context, itemID int64) ([]Edition, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT i.external_id,
			coalesce(json_extract(t.reading, '$.edition'), json_extract(t.reading, '$.title'), ''),
			substr(coalesce(json_extract(t.reading, '$.released'), ''), 1, ?),
			json_extract(t.reading, '$.tracks'),
			coalesce(json_extract(t.reading, '$.link'), '')
		FROM item_identity i
		JOIN record_reading t ON t.source = i.source AND t.external_id = i.external_id
		WHERE i.item_id = ? AND i.source = ?
		ORDER BY 3, 2, 5`,
		yearDigits, itemID, record.SourceSpotifyAlbum)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	editions := []Edition{}
	byLook := map[editionLook]int{}
	for rows.Next() {
		var edition Edition
		var albumID string
		var tracks sql.NullInt64
		if err := rows.Scan(&albumID, &edition.Title, &edition.Year, &tracks, &edition.Link); err != nil {
			return nil, err
		}
		edition.Tracks = tracks.Int64
		look := editionLook{title: edition.Title, year: edition.Year, tracks: edition.Tracks}
		if at, seen := byLook[look]; seen {
			editions[at].albumIDs = append(editions[at].albumIDs, albumID)
			continue
		}
		byLook[look] = len(editions)
		edition.albumIDs = []string{albumID}
		editions = append(editions, edition)
	}
	return editions, rows.Err()
}

func (s *Store) tracklistOfEdition(ctx context.Context, albumID string) ([]TracklistEntry, error) {
	return s.tracklist(ctx, `
		WITH listed AS (
		  SELECT reading FROM record_reading
		  WHERE source = ? AND external_id = ? AND json_type(reading, '$.tracklist') = 'array')`,
		record.SourceSpotifyAlbum, albumID)
}

func (s *Store) playsOnEditions(ctx context.Context, albumIDs []string) (int64, error) {
	args := append([]any{record.SourceSpotifyTrackID, record.SourceSpotify, record.SignalPlay, record.SourceSpotifyAlbum}, stringsAsArgs(albumIDs)...)
	var plays int64
	err := s.db.QueryRowContext(ctx, `
		SELECT count(*) FROM record_observation
		WHERE about_source = ? AND source = ? AND signal = ? AND about_external_id IN (
		  SELECT json_extract(t.value, '$.spotify_id') FROM record_reading r, json_each(r.reading, '$.tracklist') t
		  WHERE r.source = ? AND r.external_id IN (`+placeholders(len(albumIDs))+`))`, args...).Scan(&plays)
	return plays, err
}

func stringsAsArgs(values []string) []any {
	args := make([]any, 0, len(values))
	for _, v := range values {
		args = append(args, v)
	}
	return args
}
