package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

type Known struct {
	ItemID    int64
	Title     string
	By        string
	AlbumType string
}

func verdictOf(itemAlias, field string) string {
	return `coalesce((SELECT json_extract(v.verdicts, '$.values.` + field + `') FROM item_verdict v WHERE v.item_id = ` + itemAlias + `.id), '')`
}

func titleVerdictOf(itemAlias string) string {
	return verdictOf(itemAlias, kind.FieldTitle)
}

func (s *Store) KnownOfKind(ctx context.Context, kindName string, holding string) ([]Known, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT i.id, `+titleVerdictOf("i")+`, coalesce(`+titleVerdictOf("creator")+`, ''), `+verdictOf("i", kind.FieldAlbumType)+`
		FROM item i
		LEFT JOIN relation r ON r.from_id = i.id AND r.type = ?
		LEFT JOIN item creator ON creator.id = r.to_id
		WHERE i.kind = ? AND EXISTS (SELECT 1 FROM claim c WHERE c.item_id = i.id AND c.source = ?)
		ORDER BY i.id, r.to_id`, kind.LinkBy, kindName, holding)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	known := []Known{}
	for rows.Next() {
		var k Known
		if err := rows.Scan(&k.ItemID, &k.Title, &k.By, &k.AlbumType); err != nil {
			return nil, err
		}
		known = append(known, k)
	}
	return known, rows.Err()
}

func (s *Store) MatchOnto(ctx context.Context, id record.Identity, itemID int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error { return s.matchOnto(ctx, tx, id, itemID) })
}

func (s *Store) matchOnto(ctx context.Context, tx *sql.Tx, id record.Identity, itemID int64) error {
	matched, err := s.putMatched(ctx, tx, itemID, id)
	if err != nil {
		return err
	}
	onTheItem, err := claimsOn(ctx, tx, itemID)
	if err != nil {
		return err
	}
	return s.settle(ctx, tx, append(onTheItem, id, matched)...)
}

func (s *Store) ClaimChangedAt(ctx context.Context, id record.Identity) (string, error) {
	var changedAt string
	err := s.db.QueryRowContext(ctx, `SELECT changed_at FROM record_claim WHERE source = ? AND external_id = ?`, id.Source, id.ExternalID).Scan(&changedAt)
	if isNoRows(err) {
		return "", fmt.Errorf("%w: claim %s", ErrNotFound, id)
	}
	return changedAt, err
}

func (s *Store) RecordedClaims(ctx context.Context, source string) (map[string]json.RawMessage, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT external_id, data FROM record_claim WHERE source = ?`, source)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	recorded := map[string]json.RawMessage{}
	for rows.Next() {
		var externalID, data string
		if err := rows.Scan(&externalID, &data); err != nil {
			return nil, err
		}
		recorded[externalID] = json.RawMessage(data)
	}
	return recorded, rows.Err()
}
