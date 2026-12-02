package store

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

func measuredOfItem(field string) string {
	return `coalesce(
		(SELECT json_extract(pv.verdicts, '$.values.` + field + `') FROM item_verdict pv WHERE pv.item_id = i.id),
		(SELECT max(pm.value) FROM measure pm WHERE pm.item_id = i.id AND pm.field = '` + field + `'), 0)`
}

var playsOfItem = measuredOfItem(kind.FieldPlays)

const scoredByAp = "EXISTS (SELECT 1 FROM score s WHERE s.item_id = i.id)"

const scoredFirst = scoredByAp + " DESC"

type Reach int

const (
	EveryShown Reach = iota
	OnlyListed
	OnlyTiered
	TieredOfEveryShown
)

type Among struct {
	where string
	args  []any
	reach Reach
}

var Everything = Among{}

var Listed = Among{reach: OnlyListed}

var Tiered = Among{reach: OnlyTiered}

var EveryTiered = Among{reach: TieredOfEveryShown}

func (a Among) OnlyListed() Among {
	a.reach = OnlyListed
	return a
}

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
	ids, err := s.publicIDs(ctx, kindName, among, limit, offset)
	if err != nil {
		return nil, err
	}
	return s.itemsInOrder(ctx, ids)
}

func (s *Store) PublicIDs(ctx context.Context, kindName string, among Among, limit int) (map[int64]struct{}, error) {
	ids, err := s.publicIDs(ctx, kindName, among, limit, 0)
	if err != nil {
		return nil, err
	}
	set := map[int64]struct{}{}
	for _, id := range ids {
		set[id] = struct{}{}
	}
	return set, nil
}

func (s *Store) publicIDs(ctx context.Context, kindName string, among Among, limit, offset int) ([]int64, error) {
	where, args, err := s.publicWhere(ctx, kindName, among)
	if err != nil {
		return nil, err
	}
	return s.itemIDs(ctx, `
		SELECT i.id FROM item i
		JOIN entry e ON e.item_id = i.id
		JOIN entry_status st ON st.item_id = i.id
		LEFT JOIN item_verdict v ON v.item_id = i.id
		WHERE `+where+`
		ORDER BY `+scoredFirst+`, `+unrankedOrderOf(kindName)+` DESC, coalesce(e.updated_at, i.created_at) DESC, i.id DESC
		LIMIT ? OFFSET ?`, append(args, limit, max(0, offset))...)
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
	withPublic := []string{}
	for _, k := range kind.All() {
		where, args, err := s.publicWhere(ctx, k.Name, Everything)
		if err != nil {
			return nil, err
		}
		found, err := s.texts(ctx, `
			SELECT i.kind FROM item i
			JOIN entry e ON e.item_id = i.id
			JOIN entry_status st ON st.item_id = i.id
			WHERE `+where+` LIMIT 1`, args...)
		if err != nil {
			return nil, err
		}
		withPublic = append(withPublic, found...)
	}
	return withPublic, nil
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
	switch among.reach {
	case OnlyListed:
		listed, listedArgs, err := listedWhere(kindName, settings[kindName])
		if err != nil {
			return "", nil, err
		}
		where, args = append(where, listed), append(args, listedArgs...)
	case OnlyTiered, TieredOfEveryShown:
		tiered, tieredArgs, err := s.tieredWhere(ctx, kindName, settings[kindName], among.reach)
		if err != nil {
			return "", nil, err
		}
		where, args = append(where, tiered), append(args, tieredArgs...)
	}
	return strings.Join(where, " AND ") + among.where, append(args, among.args...), nil
}

func listedWhere(kindName string, settings KindSettings) (string, []any, error) {
	rules, args := []string{}, []any{}
	if settings.ListedFromPlays > 0 {
		rules, args = append(rules, playsOfItem+" >= ?"), append(args, settings.ListedFromPlays)
	}
	if k, found := kind.Get(kindName); found && k.UnlistedWhile != "" {
		rules = append(rules, measuredOfItem(k.UnlistedWhile)+" = 0")
	}
	if len(rules) == 0 {
		return "1", nil, nil
	}
	return "(e.visibility = ? OR " + scoredByAp + " OR (" + strings.Join(rules, " AND ") + "))", append([]any{Public}, args...), nil
}

func (s *Store) tieredWhere(ctx context.Context, kindName string, settings KindSettings, reach Reach) (string, []any, error) {
	axes, err := s.Axes(ctx)
	if err != nil {
		return "", nil, err
	}
	readTiers := slices.ContainsFunc(settings.Axes, func(key string) bool {
		axis, _ := axes.Find(key)
		return axis.Reading != nil && !slices.Contains(settings.AxesWithoutTiers, key)
	})
	switch {
	case !readTiers:
		return scoredByAp, nil, nil
	case reach == TieredOfEveryShown:
		return "1", nil, nil
	}
	return listedWhere(kindName, settings)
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
