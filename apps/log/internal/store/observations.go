package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"strings"
)

type Observation struct {
	ItemID     int64           `json:"itemId"`
	Source     string          `json:"source"`
	Signal     string          `json:"signal"`
	Key        string          `json:"key"`
	ObservedAt string          `json:"observedAt"`
	Data       json.RawMessage `json:"data"`
}

type ObserveOutcome string

const (
	Observed     ObserveOutcome = "observed"
	AlreadyKnown ObserveOutcome = "already-known"
)

func (s *Store) Observe(ctx context.Context, o record.Observation) (ObserveOutcome, error) {
	if o.About.Source == "" || o.About.ExternalID == "" || o.Source == "" || o.Signal == "" || o.Key == "" || o.ObservedAt == "" || !json.Valid(o.Data) {
		return "", fmt.Errorf("%w: an observation needs what it is about, a source, a signal, a key, a time and json data", ErrInvalid)
	}
	outcome, err := s.records.Observe(ctx, s.db, o)
	if err != nil {
		return "", err
	}
	if outcome == record.AlreadyKnown {
		return AlreadyKnown, nil
	}
	return Observed, nil
}

func (s *Store) Observations(ctx context.Context, itemID int64, source, signal string) ([]Observation, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT item_id, source, signal, key, observed_at, data FROM observation
		WHERE item_id = ? AND source = ? AND signal = ?
		ORDER BY observed_at, id`, itemID, source, signal)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	observations := []Observation{}
	for rows.Next() {
		var o Observation
		var data string
		if err := rows.Scan(&o.ItemID, &o.Source, &o.Signal, &o.Key, &o.ObservedAt, &data); err != nil {
			return nil, err
		}
		o.Data = json.RawMessage(data)
		observations = append(observations, o)
	}
	return observations, rows.Err()
}

func (s *Store) IdentitiesLastObservedAs(ctx context.Context, source string, signals []string, last string) ([]record.Identity, error) {
	if len(signals) == 0 {
		return []record.Identity{}, nil
	}
	marks := strings.TrimSuffix(strings.Repeat("?, ", len(signals)), ", ")
	args := []any{source}
	for _, signal := range signals {
		args = append(args, signal)
	}
	args = append(args, last)
	rows, err := s.db.QueryContext(ctx, `
		SELECT about_source, about_external_id FROM (
			SELECT about_source, about_external_id, signal,
				ROW_NUMBER() OVER (PARTITION BY about_source, about_external_id ORDER BY observed_at DESC, id DESC) AS recency
			FROM record_observation WHERE source = ? AND signal IN (`+marks+`)
		) WHERE recency = 1 AND signal = ?
		ORDER BY about_source, about_external_id`, args...)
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

func (s *Store) NewestObservation(ctx context.Context, about record.Identity) (record.Observation, error) {
	o := record.Observation{About: about}
	var data string
	err := s.db.QueryRowContext(ctx, `
		SELECT source, signal, key, observed_at, data FROM record_observation
		WHERE about_source = ? AND about_external_id = ?
		ORDER BY observed_at DESC, id DESC LIMIT 1`, about.Source, about.ExternalID).
		Scan(&o.Source, &o.Signal, &o.Key, &o.ObservedAt, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return record.Observation{}, ErrNotFound
	}
	if err != nil {
		return record.Observation{}, err
	}
	o.Data = json.RawMessage(data)
	return o, nil
}

func (s *Store) itemIDs(ctx context.Context, query string, args ...any) ([]int64, error) {
	return s.itemIDsWith(ctx, s.db, query, args...)
}

func (s *Store) itemIDsWith(ctx context.Context, q queryer, query string, args ...any) ([]int64, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	itemIDs := []int64{}
	for rows.Next() {
		var itemID int64
		if err := rows.Scan(&itemID); err != nil {
			return nil, err
		}
		itemIDs = append(itemIDs, itemID)
	}
	return itemIDs, rows.Err()
}

func (s *Store) ObservedButUnknown(ctx context.Context, source, signal, aboutSource string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT o.about_external_id FROM record_observation o
		WHERE o.source = ? AND o.signal = ? AND o.about_source = ?
			AND NOT EXISTS (SELECT 1 FROM item_identity i WHERE i.source = o.about_source AND i.external_id = o.about_external_id)
		ORDER BY o.about_external_id`, source, signal, aboutSource)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) LinkedButUnknown(ctx context.Context, fromSource, toSource string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT l.to_external_id FROM link l
		WHERE l.from_source = ? AND l.to_source = ?
			AND NOT EXISTS (SELECT 1 FROM record_claim c WHERE c.source = l.to_source AND c.external_id = l.to_external_id)
		ORDER BY l.to_external_id`, fromSource, toSource)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) OldestObservedAt(ctx context.Context, source, signal, keyPrefix string) (string, error) {
	var at string
	err := s.db.QueryRowContext(ctx, `
		SELECT observed_at FROM record_observation
		WHERE source = ? AND signal = ? AND substr(key, 1, length(?)) = ?
		ORDER BY observed_at LIMIT 1`, source, signal, keyPrefix, keyPrefix).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return at, err
}
