package store

import (
	"context"
	"encoding/json"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
)

const catalogued = "2021-05"

type Pressing struct {
	Link              string `json:"link"`
	Format            string `json:"format"`
	Label             string `json:"label,omitempty"`
	CatalogueNumber   string `json:"catalogueNumber,omitempty"`
	PressingYear      string `json:"pressingYear,omitempty"`
	InCollectionSince string `json:"inCollectionSince,omitempty"`
	Folder            string `json:"folder,omitempty"`
}

func (s *Store) PressingsOf(ctx context.Context, itemID int64) ([]Pressing, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT t.reading, coalesce(rel.reading, '{}')
		FROM item_identity i
		JOIN record_reading t ON t.source = i.source AND t.external_id = i.external_id
		LEFT JOIN record_reading rel ON rel.source = ? AND rel.external_id = json_extract(t.reading, '$.release_id')
		WHERE i.item_id = ? AND i.source = ?
		ORDER BY json_extract(t.reading, '$.date_added'), CAST(i.external_id AS INTEGER)`,
		record.SourceDiscogsRelease, itemID, record.SourceDiscogsTake)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	pressings := []Pressing{}
	for rows.Next() {
		var take, release string
		if err := rows.Scan(&take, &release); err != nil {
			return nil, err
		}
		pressing, err := pressingOf(take, release)
		if err != nil {
			return nil, err
		}
		pressings = append(pressings, pressing)
	}
	return pressings, rows.Err()
}

func pressingOf(take, release string) (Pressing, error) {
	var copy, details map[string]any
	if err := json.Unmarshal([]byte(take), &copy); err != nil {
		return Pressing{}, err
	}
	if err := json.Unmarshal([]byte(release), &details); err != nil {
		return Pressing{}, err
	}
	pressing := Pressing{
		Link:            text(details, "link"),
		Format:          text(details, "format"),
		Label:           text(details, "label"),
		CatalogueNumber: text(details, "catalogue_number"),
		PressingYear:    text(details, "pressing_year"),
		Folder:          text(copy, "folder"),
	}
	if since := text(copy, "date_added"); len(since) < len(catalogued) || since[:len(catalogued)] != catalogued {
		pressing.InCollectionSince = since
	}
	return pressing, nil
}

func text(values map[string]any, field string) string {
	value, _ := values[field].(string)
	return value
}
