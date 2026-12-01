package store

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
)

const scoredFirst = "EXISTS (SELECT 1 FROM score s WHERE s.item_id = i.id) DESC"

func (s *Store) PublicItems(ctx context.Context, kindName string, limit int) ([]ItemView, error) {
	if limit < 1 {
		return nil, fmt.Errorf("%w: public items take a positive limit", ErrInvalid)
	}
	where, args, err := s.publicWhere(ctx, kindName)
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
		LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	return s.itemsInOrder(ctx, ids)
}

func (s *Store) CountPublic(ctx context.Context, kindName string) (int, error) {
	where, args, err := s.publicWhere(ctx, kindName)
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
	where, args, err := s.publicWhere(ctx, "")
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT i.kind FROM item i
		JOIN entry e ON e.item_id = i.id
		JOIN entry_status st ON st.item_id = i.id
		WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	kinds := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		kinds = append(kinds, name)
	}
	return kinds, rows.Err()
}

func (s *Store) publicWhere(ctx context.Context, kindName string) (string, []any, error) {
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
	return strings.Join(where, " AND "), args, nil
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
