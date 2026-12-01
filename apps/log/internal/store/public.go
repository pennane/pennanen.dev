package store

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

const playsOfItem = `coalesce(
		(SELECT json_extract(pv.verdicts, '$.values.` + kind.FieldPlays + `') FROM item_verdict pv WHERE pv.item_id = i.id),
		(SELECT max(pm.value) FROM measure pm WHERE pm.item_id = i.id AND pm.field = '` + kind.FieldPlays + `'), 0)`

const scoredFirst = "EXISTS (SELECT 1 FROM score s WHERE s.item_id = i.id) DESC"

type Reach int

const (
	EveryShown Reach = iota
	OnlyListed
)

type Among struct {
	where string
	args  []any
	reach Reach
}

var Everything = Among{}

var Listed = Among{reach: OnlyListed}

func MadeBy(creatorID int64) Among {
	return Among{
		where: " AND i.id IN (SELECT r.from_id FROM relation r WHERE r.type = ? AND r.to_id = ?)",
		args:  []any{kind.LinkBy, creatorID},
	}
}

func (s *Store) PublicItems(ctx context.Context, kindName string, among Among, limit, offset int) ([]ItemView, error) {
	if limit < 1 {
		return nil, fmt.Errorf("%w: public items take a positive limit", ErrInvalid)
	}
	where, args, err := s.publicWhere(ctx, kindName, among)
	if err != nil {
		return nil, err
	}
	ids, err := s.itemIDs(ctx, `
		SELECT i.id FROM item i
		JOIN entry e ON e.item_id = i.id
		JOIN entry_status st ON st.item_id = i.id
		LEFT JOIN item_verdict v ON v.item_id = i.id
		WHERE `+where+`
		ORDER BY `+scoredFirst+`, `+unrankedOrderOf(kindName)+` DESC, coalesce(e.updated_at, i.created_at) DESC, i.id DESC
		LIMIT ? OFFSET ?`, append(args, limit, max(0, offset))...)
	if err != nil {
		return nil, err
	}
	return s.itemsInOrder(ctx, ids)
}

func (s *Store) CountPublic(ctx context.Context, kindName string, among Among) (int, error) {
	where, args, err := s.publicWhere(ctx, kindName, among)
	if err != nil {
		return 0, err
	}
	var count int
	err = s.db.QueryRowContext(ctx, `
		SELECT count(*) FROM item i
		JOIN entry e ON e.item_id = i.id
		JOIN entry_status st ON st.item_id = i.id
		WHERE `+where, args...).Scan(&count)
	return count, err
}

func (s *Store) KindsWithSomethingPublic(ctx context.Context) ([]string, error) {
	where, args, err := s.publicWhere(ctx, "", Everything)
	if err != nil {
		return nil, err
	}
	return s.texts(ctx, `
		SELECT DISTINCT i.kind FROM item i
		JOIN entry e ON e.item_id = i.id
		JOIN entry_status st ON st.item_id = i.id
		WHERE `+where, args...)
}

func (s *Store) KindsMadeBy(ctx context.Context, creatorID int64) ([]string, error) {
	return s.texts(ctx, `
		SELECT DISTINCT i.kind FROM relation r JOIN item i ON i.id = r.from_id
		WHERE r.type = ? AND r.to_id = ? ORDER BY i.kind`, kind.LinkBy, creatorID)
}

func (s *Store) MadeOfKind(ctx context.Context, creatorID int64, kindName string) ([]int64, error) {
	return s.itemIDs(ctx, `
		SELECT r.from_id FROM relation r JOIN item i ON i.id = r.from_id
		WHERE r.type = ? AND r.to_id = ? AND i.kind = ? ORDER BY r.from_id`, kind.LinkBy, creatorID, kindName)
}

func (s *Store) CreatorsOf(ctx context.Context, itemID int64) ([]int64, error) {
	return s.itemIDs(ctx, `SELECT r.to_id FROM relation r WHERE r.type = ? AND r.from_id = ? ORDER BY r.to_id`, kind.LinkBy, itemID)
}

func (s *Store) texts(ctx context.Context, query string, args ...any) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []string{}
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		found = append(found, value)
	}
	return found, rows.Err()
}

func (s *Store) publicWhere(ctx context.Context, kindName string, among Among) (string, []any, error) {
	settings, err := s.AllKindSettings(ctx)
	if err != nil {
		return "", nil, err
	}
	where, args := []string{shownItems}, []any{}
	if kindName != "" {
		where, args = append(where, "i.kind = ?"), append(args, kindName)
	}
	shownWhenAuto, autoArgs := shownWhenAutoOf(settings, kindName)
	where = append(where, "(e.visibility = ? OR (e.visibility = ? AND "+shownWhenAuto+"))")
	args = append(append(args, Public, Auto), autoArgs...)
	if floor := settings[kindName].ListedFromPlays; among.reach == OnlyListed && floor > 0 {
		where = append(where, playsOfItem+" >= ?")
		args = append(args, floor)
	}
	return strings.Join(where, " AND ") + among.where, append(args, among.args...), nil
}

func shownWhenAutoOf(settings map[string]KindSettings, kindName string) (string, []any) {
	each, args := []string{}, []any{}
	for _, name := range slices.Sorted(maps.Keys(settings)) {
		statuses := settings[name].StatusesShown
		if kindName != "" && name != kindName || len(statuses) == 0 {
			continue
		}
		each = append(each, "(i.kind = ? AND st.status IN ("+placeholders(len(statuses))+"))")
		args = append(args, name)
		for _, status := range statuses {
			args = append(args, status)
		}
	}
	if len(each) == 0 {
		return "0", nil
	}
	return "(" + strings.Join(each, " OR ") + ")", args
}
