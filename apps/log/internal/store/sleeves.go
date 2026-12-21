package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

const apSleevePrefix = "sleeve/"

type SleeveSide string

const (
	SleeveFront SleeveSide = "front"
	SleeveBack  SleeveSide = "back"
)

func ParseSleeveSide(text string) (SleeveSide, error) {
	switch side := SleeveSide(text); side {
	case SleeveFront, SleeveBack:
		return side, nil
	}
	return "", fmt.Errorf("%w: a sleeve side is %s or %s", ErrInvalid, SleeveFront, SleeveBack)
}

type SleevePhoto struct {
	Original string `json:"original"`
	Display  string `json:"display"`
}

type Sleeve struct {
	Front *SleevePhoto `json:"front,omitempty"`
	Back  *SleevePhoto `json:"back,omitempty"`
}

func (s *Sleeve) Side(side SleeveSide) *SleevePhoto {
	switch {
	case s == nil:
		return nil
	case side == SleeveFront:
		return s.Front
	case side == SleeveBack:
		return s.Back
	}
	return nil
}

type apSleevePhoto struct {
	Sleeve sidedPhoto `json:"sleeve"`
}

type sidedPhoto struct {
	Side SleeveSide `json:"side"`
	SleevePhoto
}

func sleeveIdentity(side SleeveSide, key record.Identity) record.Identity {
	return apIdentity(apSleevePrefix, string(side), key.String())
}

func sleevePrefixOf(side SleeveSide) string {
	return apSleevePrefix + string(side) + "/"
}

func (s *Store) SetSleevePhoto(ctx context.Context, itemID int64, side SleeveSide, photo SleevePhoto) error {
	if photo.Original == "" || photo.Display == "" {
		return fmt.Errorf("%w: a sleeve photo needs its original and its display size", ErrInvalid)
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := requireSideOf(ctx, tx, itemID, side); err != nil {
			return err
		}
		key, err := s.keyOf(ctx, tx, itemID)
		if err != nil {
			return err
		}
		id := sleeveIdentity(side, key)
		if err := s.takeSleeveSideOff(ctx, tx, itemID, side, id); err != nil {
			return err
		}
		raw, err := json.Marshal(apSleevePhoto{Sleeve: sidedPhoto{Side: side, SleevePhoto: photo}})
		if err != nil {
			return err
		}
		return s.putClaimOn(ctx, tx, itemID, id, raw)
	})
}

func (s *Store) RemoveSleevePhoto(ctx context.Context, itemID int64, side SleeveSide) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := requireSideOf(ctx, tx, itemID, side); err != nil {
			return err
		}
		return s.takeSleeveSideOff(ctx, tx, itemID, side, record.Identity{})
	})
}

var sleeveSidesOf = map[string][]SleeveSide{
	kind.Album:  {SleeveFront, SleeveBack},
	kind.Book:   {SleeveFront},
	kind.Author: {SleeveFront},
}

func requireSide(k kind.Kind, side SleeveSide) error {
	if !slices.Contains(sleeveSidesOf[k.Name], side) {
		return fmt.Errorf("%w: a %s has no %s photo", ErrInvalid, k.Name, side)
	}
	return nil
}

func requireSideOf(ctx context.Context, q queryer, itemID int64, side SleeveSide) error {
	k, err := lookupKind(ctx, q, itemID)
	if err != nil {
		return err
	}
	return requireSide(k, side)
}

func (s *Store) takeSleeveSideOff(ctx context.Context, tx *sql.Tx, itemID int64, side SleeveSide, keep record.Identity) error {
	held, err := sleeveRecordsOn(ctx, tx, itemID, side)
	if err != nil {
		return err
	}
	removed := []record.Identity{}
	for _, id := range held {
		if id == keep {
			continue
		}
		if _, err := s.records.RemoveClaim(ctx, tx, id); err != nil {
			return err
		}
		removed = append(removed, id)
	}
	for _, id := range removed {
		if _, err := s.world.Release(ctx, tx, id); err != nil {
			return err
		}
	}
	return nil
}

func sleeveRecordsOn(ctx context.Context, q queryer, itemID int64, side SleeveSide) ([]record.Identity, error) {
	prefix := sleevePrefixOf(side)
	rows, err := q.QueryContext(ctx, `
		SELECT external_id FROM item_identity
		WHERE item_id = ? AND source = ? AND substr(external_id, 1, length(?)) = ?
		ORDER BY external_id`, itemID, record.SourceAP, prefix, prefix)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []record.Identity{}
	for rows.Next() {
		id := identityOf(record.SourceAP, "")
		if err := rows.Scan(&id.ExternalID); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) SleeveOf(ctx context.Context, itemID int64) (*Sleeve, error) {
	sleeves, err := s.sleevesOf(ctx, []int64{itemID})
	return sleeves[itemID], err
}

func (s *Store) sleevesOf(ctx context.Context, itemIDs []int64) (map[int64]*Sleeve, error) {
	sleeves := map[int64]*Sleeve{}
	if len(itemIDs) == 0 {
		return sleeves, nil
	}
	err := forChunks(itemIDs, func(chunk []int64) error {
		rows, err := s.db.QueryContext(ctx, `
			SELECT i.item_id, r.reading FROM item_identity i
			JOIN record_reading r ON r.source = i.source AND r.external_id = i.external_id
			JOIN record_claim c ON c.source = i.source AND c.external_id = i.external_id
			WHERE i.item_id IN (`+placeholders(len(chunk))+`) AND i.source = ? AND substr(i.external_id, 1, length(?)) = ?
			ORDER BY c.changed_at, i.external_id`, append(int64sAsArgs(chunk), record.SourceAP, apSleevePrefix, apSleevePrefix)...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var itemID int64
			var raw string
			if err := rows.Scan(&itemID, &raw); err != nil {
				return err
			}
			var given apSleevePhoto
			if err := json.Unmarshal([]byte(raw), &given); err != nil {
				return err
			}
			newestWins := sleeves[itemID]
			if newestWins == nil {
				newestWins = &Sleeve{}
				sleeves[itemID] = newestWins
			}
			photo := given.Sleeve.SleevePhoto
			switch given.Sleeve.Side {
			case SleeveFront:
				newestWins.Front = &photo
			case SleeveBack:
				newestWins.Back = &photo
			}
		}
		return rows.Err()
	})
	return sleeves, err
}

func (s *Store) attachSleeves(ctx context.Context, ids []int64, byID map[int64]*ItemView) error {
	sleeves, err := s.sleevesOf(ctx, ids)
	if err != nil {
		return err
	}
	for id, sleeve := range sleeves {
		byID[id].Sleeve = sleeve
	}
	return nil
}

type OwnedRelease struct {
	Title   string   `json:"title"`
	Artists []string `json:"artists"`
}

type OwnedAlbum struct {
	ItemID   int64          `json:"itemId"`
	Releases []OwnedRelease `json:"releases"`
	Sleeve   *Sleeve        `json:"sleeve,omitempty"`
}

func (s *Store) OwnedAlbums(ctx context.Context) ([]OwnedAlbum, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT i.item_id, rel.external_id, rel.reading
		FROM item_identity i
		JOIN item it ON it.id = i.item_id AND it.kind = ?
		JOIN record_reading t ON t.source = i.source AND t.external_id = i.external_id
		JOIN record_reading rel ON rel.source = ? AND rel.external_id = json_extract(t.reading, '$.release_id')
		WHERE i.source = ?
		ORDER BY i.item_id, rel.external_id`, kind.Album, record.SourceDiscogsRelease, record.SourceDiscogsTake)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	owned := []OwnedAlbum{}
	for rows.Next() {
		var itemID int64
		var releaseID, raw string
		if err := rows.Scan(&itemID, &releaseID, &raw); err != nil {
			return nil, err
		}
		var release struct {
			Title   string   `json:"title"`
			Artists []string `json:"artists"`
		}
		if err := json.Unmarshal([]byte(raw), &release); err != nil {
			return nil, err
		}
		if len(owned) == 0 || owned[len(owned)-1].ItemID != itemID {
			owned = append(owned, OwnedAlbum{ItemID: itemID})
		}
		last := &owned[len(owned)-1]
		last.Releases = append(last.Releases, OwnedRelease{Title: release.Title, Artists: release.Artists})
	}
	return owned, rows.Err()
}
