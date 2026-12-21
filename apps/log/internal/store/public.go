package store

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

func verdictOfItem(field string) string {
	return `(SELECT json_extract(pv.verdicts, '$.values.` + field + `') FROM item_verdict pv WHERE pv.item_id = i.id)`
}

func measuredOfItem(field string) string {
	return `coalesce(
		` + verdictOfItem(field) + `,
		(SELECT max(pm.value) FROM measure pm WHERE pm.item_id = i.id AND pm.field = '` + field + `'), 0)`
}

var owned = measuredOfItem(kind.FieldCopies) + " >= 1"

const scoredByAp = "EXISTS (SELECT 1 FROM score s WHERE s.item_id = i.id)"

const scoredFirst = scoredByAp + " DESC"

type Reach int

const (
	EveryShown Reach = iota
	OnlyListed
	OnlyTiered
)

const byAnyone int64 = 0

type Among struct {
	reach  Reach
	madeBy int64
}

var Everything = Among{}

var Listed = Among{reach: OnlyListed}

var Tiered = Among{reach: OnlyTiered}

func (a Among) OnlyListed() Among {
	a.reach = OnlyListed
	return a
}

func MadeBy(creatorID int64) Among {
	return Among{madeBy: creatorID}
}

func (s *Store) PublicItems(ctx context.Context, kindName string, among Among, limit, offset int) ([]ItemView, error) {
	if limit < 1 {
		return nil, fmt.Errorf("%w: public items take a positive limit", ErrInvalid)
	}
	ids, err := s.publicIDs(ctx, kindName, among)
	if err != nil {
		return nil, err
	}
	return s.itemsInOrder(ctx, pageOf(ids, limit, offset))
}

func (s *Store) PublicIDs(ctx context.Context, kindName string, among Among, limit int) (map[int64]struct{}, error) {
	ids, err := s.publicIDs(ctx, kindName, among)
	if err != nil {
		return nil, err
	}
	set := map[int64]struct{}{}
	for _, id := range pageOf(ids, limit, 0) {
		set[id] = struct{}{}
	}
	return set, nil
}

func (s *Store) CountPublic(ctx context.Context, kindName string, among Among) (int, error) {
	ids, err := s.publicIDs(ctx, kindName, among)
	return len(ids), err
}

func (s *Store) KindsWithSomethingPublic(ctx context.Context) ([]string, error) {
	withPublic := []string{}
	for _, k := range kind.Listed() {
		order, err := s.publicOrder(ctx, k.Name, EveryShown)
		if err != nil {
			return nil, err
		}
		if len(order) > 0 {
			withPublic = append(withPublic, k.Name)
		}
	}
	return withPublic, nil
}

func (s *Store) KindsMadeBy(ctx context.Context, creatorID int64) ([]string, error) {
	credited, args := creditedOnTheItem()
	return s.texts(ctx, `
		SELECT DISTINCT i.kind FROM relation r JOIN item i ON i.id = r.from_id
		WHERE `+credited+` AND r.to_id = ? ORDER BY i.kind`, append(args, creatorID)...)
}

func (s *Store) MadeOfKind(ctx context.Context, creatorID int64, kindName string) ([]int64, error) {
	credited, args := creditedOnTheItem()
	return s.itemIDs(ctx, `
		SELECT DISTINCT r.from_id FROM relation r JOIN item i ON i.id = r.from_id
		WHERE `+credited+` AND r.to_id = ? AND i.kind = ? ORDER BY r.from_id`, append(args, creatorID, kindName)...)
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

func (s *Store) publicWhere(ctx context.Context, kindName string, reach Reach) (string, []any, error) {
	settings, err := s.AllKindSettings(ctx)
	if err != nil {
		return "", nil, err
	}
	neverListed, args := notOfANeverListedKind()
	wanted, wantedArgs := notAWantedBook()
	where := []string{shownItems, neverListed, wanted}
	args = append(args, wantedArgs...)
	if kindName != "" {
		where, args = append(where, "i.kind = ?"), append(args, kindName)
	}
	if kindName != kind.Book {
		throughBooks, throughArgs, err := s.authorsShownThroughTheirBooks(ctx)
		if err != nil {
			return "", nil, err
		}
		where, args = append(where, throughBooks), append(args, throughArgs...)
	}
	shownWhenAuto, autoArgs := shownWhenAutoOf(settings, kindName)
	where = append(where, "(e.visibility = ? OR (e.visibility = ? AND ("+shownWhenAuto+" OR "+owned+")))")
	args = append(append(args, Public, Auto), autoArgs...)
	k, _ := kind.Get(kindName)
	switch reach {
	case OnlyListed:
		listed, listedArgs := listedWhere(k, settings[kindName])
		where, args = append(where, listed), append(args, listedArgs...)
	case OnlyTiered:
		tiered, tieredArgs, err := s.tieredWhere(ctx, k, settings[kindName])
		if err != nil {
			return "", nil, err
		}
		where, args = append(where, tiered), append(args, tieredArgs...)
	}
	return strings.Join(where, " AND "), args, nil
}

func notOfANeverListedKind() (string, []any) {
	args := []any{}
	for _, k := range kind.All() {
		if k.Listing == kind.NeverListed {
			args = append(args, k.Name)
		}
	}
	return "i.kind NOT IN (" + placeholders(len(args)) + ")", args
}

func listedWhere(k kind.Kind, settings KindSettings) (string, []any) {
	switch k.Listing {
	case kind.ListedFromPlays:
		if settings.ListedFromPlays < 1 {
			return "1", nil
		}
		return listedOrKeptByAp(measuredOfItem(settings.ListedPlaysCounted)+" >= ?", []any{settings.ListedFromPlays})
	case kind.ListedWhenHeardThrough:
		banded, bandedArgs := bandedWhere(settings.Listening.BandFloors)
		rule := verdictOfItem(kind.FieldAlbumType) + " = ? AND " + measuredOfItem(kind.FieldHeardShare) + " >= ? AND " + banded
		return listedOrKeptByAp(rule, append([]any{kind.AlbumTypeAlbum, kind.HeardThroughShare}, bandedArgs...))
	case kind.ListedOffNoise:
		return listedOrKeptByAp(bandedWhere(settings.Listening.BandFloors))
	}
	return "1", nil
}

func listedOrKeptByAp(rule string, args []any) (string, []any) {
	return "(e.visibility = ? OR " + scoredByAp + " OR " + owned + " OR (" + rule + "))", append([]any{Public}, args...)
}

var listensIn = map[kind.Window]string{
	kind.LastNinetyDays: kind.FieldRecentListens,
	kind.InTotal:        kind.FieldListens,
}

func bandedWhere(floors kind.BandFloors) (string, []any) {
	each, args := []string{}, []any{}
	for band, floor := range floors {
		each = append(each, measuredOfItem(listensIn[kind.BandWindows[band]])+" / ? >= ?")
		args = append(args, float64(kind.Thousandths), floor)
	}
	return "(" + strings.Join(each, " OR ") + ")", args
}

func (s *Store) tieredWhere(ctx context.Context, k kind.Kind, settings KindSettings) (string, []any, error) {
	axes, err := s.Axes(ctx)
	if err != nil {
		return "", nil, err
	}
	readTiers := slices.ContainsFunc(settings.Axes, func(key string) bool {
		axis, _ := axes.Find(key)
		return axis.Reading != nil && !slices.Contains(settings.AxesWithoutTiers, key)
	})
	if !readTiers {
		return scoredByAp, nil, nil
	}
	listed, args := listedWhere(k, settings)
	return listed, args, nil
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
