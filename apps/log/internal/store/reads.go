package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/rule"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/verdict"
	"slices"
	"strings"
)

const shownItems = "i.id IN (SELECT item_id FROM shown_entry)"

const dismissedItems = "i.id IN (SELECT item_id FROM dismissal)"

func (s *Store) ListItems(ctx context.Context, filter ItemFilter) ([]ItemView, error) {
	where, args, err := s.itemsWhere(ctx, filter)
	if err != nil {
		return nil, err
	}
	if filter.Limit > 0 {
		return s.firstItems(ctx, filter, where, args)
	}
	views, err := s.queryViews(ctx, where, args...)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(views, func(v ItemView) bool { return !matchesQuery(v, filter) }), nil
}

func (s *Store) CountItems(ctx context.Context, filter ItemFilter) (int, error) {
	if filter.Query != "" {
		return 0, fmt.Errorf("%w: a count takes no title query", ErrInvalid)
	}
	where, args, err := s.itemsWhere(ctx, filter)
	if err != nil {
		return 0, err
	}
	var count int
	err = s.db.QueryRowContext(ctx, `
		SELECT count(*) FROM item i
		LEFT JOIN entry e ON e.item_id = i.id
		LEFT JOIN entry_status st ON st.item_id = i.id
		WHERE `+where, args...).Scan(&count)
	return count, err
}

func (s *Store) firstItems(ctx context.Context, filter ItemFilter, where string, args []any) ([]ItemView, error) {
	if filter.Query != "" {
		return nil, fmt.Errorf("%w: a limit takes no title query", ErrInvalid)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT i.id FROM item i
		LEFT JOIN entry e ON e.item_id = i.id
		LEFT JOIN entry_status st ON st.item_id = i.id
		LEFT JOIN item_verdict v ON v.item_id = i.id
		WHERE `+where+`
		ORDER BY `+unrankedOrderOf(filter.Kind)+` DESC, coalesce(e.updated_at, i.created_at) DESC, i.id DESC
		LIMIT ?`, append(args, filter.Limit)...)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return s.itemsInOrder(ctx, ids)
}

func (s *Store) itemsInOrder(ctx context.Context, ids []int64) ([]ItemView, error) {
	if len(ids) == 0 {
		return []ItemView{}, nil
	}
	views, err := s.queryViews(ctx, "i.id IN ("+placeholders(len(ids))+")", int64sAsArgs(ids)...)
	if err != nil {
		return nil, err
	}
	position := map[int64]int{}
	for i, id := range ids {
		position[id] = i
	}
	slices.SortFunc(views, func(a, b ItemView) int { return position[a.ID] - position[b.ID] })
	return views, nil
}

func unrankedOrderOf(kindName string) string {
	k, known := kind.Get(kindName)
	if !known || k.UnrankedOrder == "" {
		return "NULL"
	}
	return `coalesce(json_extract(v.verdicts, '$.values.` + k.UnrankedOrder + `'),
		(SELECT max(m.value) FROM measure m WHERE m.item_id = i.id AND m.field = '` + k.UnrankedOrder + `'), 0)`
}

func (s *Store) itemsWhere(ctx context.Context, filter ItemFilter) (string, []any, error) {
	which := shownItems
	switch filter.Dismissal {
	case "":
	case Dismissed:
		which = dismissedItems
	default:
		return "", nil, fmt.Errorf("%w: dismissal filter takes %q", ErrInvalid, Dismissed)
	}
	where, args := []string{which}, []any{}
	if filter.Kind != "" {
		where, args = append(where, "i.kind = ?"), append(args, filter.Kind)
	}
	if filter.Status != "" {
		where, args = append(where, "st.status = ?"), append(args, filter.Status)
	}
	if filter.Suggested != "" {
		where = append(where, "EXISTS (SELECT 1 FROM proposal p WHERE p.item_id = i.id AND p.rule = ? AND p.strength = ?)")
		args = append(args, filter.Suggested, rule.Suggesting)
	}
	if filter.Visibility != "" {
		where, args = append(where, "e.visibility = ?"), append(args, filter.Visibility)
	}
	if filter.Tag != "" {
		where = append(where, "EXISTS (SELECT 1 FROM entry_tag t WHERE t.item_id = i.id AND (t.tag = ? OR t.tag LIKE ? ESCAPE '\\'))")
		args = append(args, filter.Tag, escapeLike(filter.Tag)+"/%")
	}
	switch filter.Needs {
	case NeedsNothing:
	case NeedsMatch:
		k, known := kind.Get(filter.Kind)
		if !known || k.IdentitySource == "" {
			return "", nil, fmt.Errorf("%w: needs=match takes a kind that has an identity source", ErrInvalid)
		}
		claimedOrAnswered, answeredArgs := claimedOrAnsweredFrom("m", []string{k.IdentitySource})
		where = append(where, "NOT EXISTS (SELECT 1 FROM claim m WHERE m.item_id = i.id AND ("+claimedOrAnswered+"))")
		args = append(args, answeredArgs...)
	case NeedsScore:
		scored, scoredArgs := inStatusToScore()
		where = append(where, scored, "NOT EXISTS (SELECT 1 FROM score s WHERE s.item_id = i.id)")
		args = append(args, scoredArgs...)
		if holdsBooks(filter.Kind) {
			unasked, err := s.versionsNotAskedToScore(ctx)
			if err != nil {
				return "", nil, err
			}
			where = append(where, "i.id NOT IN ("+placeholders(len(unasked))+")")
			args = append(args, int64sAsArgs(unasked)...)
		}
	default:
		return "", nil, fmt.Errorf("%w: unknown need %q", ErrInvalid, filter.Needs)
	}
	return strings.Join(where, " AND "), args, nil
}

func inStatusToScore() (string, []any) {
	var each []string
	var args []any
	for _, k := range kind.All() {
		if len(k.StatusesToScore) == 0 {
			continue
		}
		each = append(each, "(i.kind = ? AND st.status IN ("+placeholders(len(k.StatusesToScore))+"))")
		args = append(args, k.Name)
		for _, status := range k.StatusesToScore {
			args = append(args, status)
		}
	}
	if len(each) == 0 {
		return "0", nil
	}
	return "(" + strings.Join(each, " OR ") + ")", args
}

func matchesQuery(v ItemView, filter ItemFilter) bool {
	return filter.Query == "" || strings.Contains(strings.ToLower(verdict.Title(v.Verdicts)), strings.ToLower(filter.Query))
}

func (s *Store) CountUntriaged(ctx context.Context, kindName string) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `
		SELECT count(*) FROM shown_entry e
		JOIN item i ON i.id = e.item_id
		JOIN entry_status st ON st.item_id = e.item_id
		WHERE i.kind = ? AND st.status = ?`,
		kindName, kind.Untriaged).Scan(&count)
	return count, err
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func (s *Store) GetItem(ctx context.Context, itemID int64) (ItemView, error) {
	return s.getOne(ctx, "i.id = ?", itemID)
}

func (s *Store) GetItemBySlug(ctx context.Context, kindName, slug string) (ItemView, error) {
	return s.getOne(ctx, "i.kind = ? AND i.slug = ?", kindName, slug)
}

func (s *Store) GetItems(ctx context.Context, itemIDs []int64) ([]ItemView, error) {
	if len(itemIDs) == 0 {
		return nil, nil
	}
	return s.queryViews(ctx, "i.id IN ("+placeholders(len(itemIDs))+")", int64sAsArgs(itemIDs)...)
}

func (s *Store) getOne(ctx context.Context, where string, args ...any) (ItemView, error) {
	views, err := s.queryViews(ctx, where, args...)
	if err != nil {
		return ItemView{}, err
	}
	if len(views) == 0 {
		return ItemView{}, ErrNotFound
	}
	v := views[0]
	claims, err := s.claimsOf(ctx, []int64{v.ID})
	if err != nil {
		return v, err
	}
	for _, c := range claims {
		v.Claims = append(v.Claims, c.Claim)
	}
	if v.Relations, err = s.relationsOf(ctx, v.ID); err != nil {
		return v, err
	}
	return v, nil
}

func (s *Store) queryViews(ctx context.Context, where string, args ...any) ([]ItemView, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT i.id, i.kind, i.slug, i.created_at,
		       st.status, st.decided_by, e.logged_by, e.visibility, e.blurb, e.prose, e.time_spent, e.updated_at,
		       c.status, c.chosen_at,
		       CASE WHEN st.decided_by = ? THEN ? WHEN ks.status IS NULL THEN ? ELSE ? END,
		       d.dismissed_at
		FROM item i
		LEFT JOIN entry e ON e.item_id = i.id
		LEFT JOIN entry_status st ON st.item_id = i.id
		LEFT JOIN status_choice c ON c.item_id = i.id
		LEFT JOIN kind_status ks ON ks.kind = i.kind AND ks.status = c.status
		LEFT JOIN dismissal d ON d.item_id = i.id
		WHERE `+where+`
		ORDER BY coalesce(e.updated_at, i.created_at) DESC, i.id DESC`,
		append([]any{record.SourceAP, ChoiceDecides, ChoiceSetAside, ChoiceOutvoted}, args...)...)
	if err != nil {
		return nil, err
	}
	var views []ItemView
	byID := map[int64]*ItemView{}
	for rows.Next() {
		var v ItemView
		var status, decidedBy, loggedBy, visibility, blurb, prose, timeSpent, updatedAt sql.NullString
		var chosen, chosenAt, standing, dismissedAt sql.NullString
		if err := rows.Scan(&v.ID, &v.Kind, &v.Slug, &v.CreatedAt,
			&status, &decidedBy, &loggedBy, &visibility, &blurb, &prose, &timeSpent, &updatedAt,
			&chosen, &chosenAt, &standing, &dismissedAt); err != nil {
			rows.Close()
			return nil, err
		}
		v.DismissedAt = dismissedAt.String
		if status.Valid {
			v.Entry = &Entry{
				Status: status.String, StatusDecidedBy: decidedBy.String, LoggedBy: loggedBy.String,
				Visibility: Visibility(visibility.String), Blurb: blurb.String, Prose: prose.String,
				TimeSpent: TimeSpent(timeSpent.String), UpdatedAt: updatedAt.String,
				Scores: map[string]string{}, ReadScores: map[string]string{}, Tags: []string{}, TagsFromRules: map[string]string{},
				StatusProposals: []StatusProposal{},
			}
			if chosen.Valid {
				v.Entry.StatusChoice = &StatusChoice{
					Status:   chosen.String,
					ChosenAt: chosenAt.String,
					Standing: ChoiceStanding(standing.String),
				}
			}
		}
		views = append(views, v)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	ids := make([]int64, len(views))
	for i := range views {
		ids[i] = views[i].ID
		byID[views[i].ID] = &views[i]
	}
	readings, err := s.readingsByItem(ctx, byID)
	if err != nil {
		return nil, err
	}
	if err := s.attachVerdicts(ctx, ids, byID); err != nil {
		return nil, err
	}
	if err := s.attachMeasures(ctx, ids, byID); err != nil {
		return nil, err
	}
	if err := s.attachTakes(ctx, readings, byID); err != nil {
		return nil, err
	}
	if err := s.attachScoresAndTags(ctx, ids, byID); err != nil {
		return nil, err
	}
	if err := s.attachProposals(ctx, ids, byID); err != nil {
		return nil, err
	}
	if err := s.attachReadScores(ctx, readings, byID); err != nil {
		return nil, err
	}
	if err := s.attachSleeves(ctx, ids, byID); err != nil {
		return nil, err
	}
	if err := s.attachWorkSlugs(ctx, ids, byID); err != nil {
		return nil, err
	}
	if err := s.attachRanks(ctx, views); err != nil {
		return nil, err
	}
	return views, nil
}

func (s *Store) attachVerdicts(ctx context.Context, ids []int64, byID map[int64]*ItemView) error {
	for _, v := range byID {
		v.Verdicts = verdict.Verdicts{Values: map[string]any{}, SourceOf: map[string]string{}}
	}
	err := forChunks(ids, func(chunk []int64) error {
		rows, err := s.db.QueryContext(ctx, `
			SELECT item_id, verdicts FROM item_verdict WHERE item_id IN (`+placeholders(len(chunk))+`)`, int64sAsArgs(chunk)...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			var stored string
			if err := rows.Scan(&id, &stored); err != nil {
				return err
			}
			v := byID[id]
			k, known := kind.Get(v.Kind)
			if !known {
				continue
			}
			if v.Verdicts, err = verdict.DecodeVerdicts(k, json.RawMessage(stored)); err != nil {
				return fmt.Errorf("verdicts of item %d: %w", id, err)
			}
		}
		return rows.Err()
	})
	return err
}

func (s *Store) attachReadScores(ctx context.Context, readings map[int64][]reading.Reading, byID map[int64]*ItemView) error {
	axes, err := s.Axes(ctx)
	if err != nil {
		return err
	}
	read := slices.DeleteFunc(slices.Clone(axes), func(a Axis) bool { return a.Sort() == OwnAxis })
	if len(read) == 0 {
		return nil
	}
	settings, err := s.AllKindSettings(ctx)
	if err != nil {
		return err
	}
	ids := make([]int64, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	measures, err := s.measuresOf(ctx, ids)
	if err != nil {
		return err
	}
	for id, v := range byID {
		k, known := kind.Get(v.Kind)
		if !known || v.Entry == nil {
			continue
		}
		for _, axis := range read {
			if !settings[k.Name].Uses(axis.Key) {
				continue
			}
			if axis.Sort() == BandAxis {
				if band, banded := bandOf(settings[k.Name], measures, id); banded && int(band) < len(axis.Divisions) {
					v.Entry.ReadScores[axis.Key] = axis.Divisions[band].Key
				}
				continue
			}
			value, present := verdict.Number(k, readings[id], axis.Reading.Source, axis.Reading.Field)
			if measured, isMeasured := measures[measureKey{id, axis.Reading.Source, axis.Reading.Field}]; isMeasured && !present {
				value, present = float64(measured), true
			}
			if !present {
				continue
			}
			if division, inRange := axis.DivisionReadAs(value); inRange {
				v.Entry.ReadScores[axis.Key] = division
			}
		}
	}
	return nil
}

func bandOf(settings KindSettings, measures map[measureKey]int64, itemID int64) (kind.Band, bool) {
	if settings.Listening == nil {
		return kind.Noise, false
	}
	inListens := func(field string) float64 {
		return float64(measures[measureKey{itemID, record.SourceSpotify, field}]) / float64(kind.Thousandths)
	}
	listens := kind.Listens{Recent: inListens(kind.FieldRecentListens), Total: inListens(kind.FieldListens)}
	return settings.Listening.BandFloors.BandOf(listens), true
}

type itemClaim struct {
	itemID int64
	reading.Claim
}

func (s *Store) claimsOf(ctx context.Context, ids []int64) ([]itemClaim, error) {
	var claims []itemClaim
	err := forChunks(ids, func(chunk []int64) error {
		rows, err := s.db.QueryContext(ctx, `
			SELECT item_id, source, external_id, data, fetched_at FROM claim
			WHERE item_id IN (`+placeholders(len(chunk))+`) ORDER BY item_id, source, external_id`, int64sAsArgs(chunk)...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c itemClaim
			var data string
			if err := rows.Scan(&c.itemID, &c.Source, &c.ExternalID, &data, &c.FetchedAt); err != nil {
				return err
			}
			c.Data = json.RawMessage(data)
			claims = append(claims, c)
		}
		return rows.Err()
	})
	return claims, err
}

func (s *Store) attachScoresAndTags(ctx context.Context, ids []int64, byID map[int64]*ItemView) error {
	return forChunks(ids, func(chunk []int64) error {
		in, args := placeholders(len(chunk)), int64sAsArgs(chunk)
		rows, err := s.db.QueryContext(ctx, `SELECT item_id, axis, division FROM score WHERE item_id IN (`+in+`)`, args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id int64
			var axis, division string
			if err := rows.Scan(&id, &axis, &division); err != nil {
				rows.Close()
				return err
			}
			if v := byID[id]; v.Entry != nil {
				v.Entry.Scores[axis] = division
			}
		}
		rows.Close()
		rows, err = s.db.QueryContext(ctx, `SELECT item_id, tag, decided_by FROM entry_tag WHERE item_id IN (`+in+`) ORDER BY tag`, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			var t, decidedBy string
			if err := rows.Scan(&id, &t, &decidedBy); err != nil {
				return err
			}
			if v := byID[id]; v.Entry != nil {
				v.Entry.Tags = append(v.Entry.Tags, t)
				if decidedBy != record.SourceAP {
					v.Entry.TagsFromRules[t] = decidedBy
				}
			}
		}
		return rows.Err()
	})
}

func (s *Store) relationsOf(ctx context.Context, itemID int64) ([]Relation, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT from_id, type, to_id FROM relation WHERE from_id = ?
		UNION
		SELECT from_id, type, to_id FROM relation WHERE to_id = ?
		ORDER BY type, from_id, to_id`, itemID, itemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var relations []Relation
	for rows.Next() {
		var r Relation
		if err := rows.Scan(&r.FromID, &r.Type, &r.ToID); err != nil {
			return nil, err
		}
		relations = append(relations, r)
	}
	return relations, rows.Err()
}

const sqliteVariableLimit = 500

func forChunks(ids []int64, work func(chunk []int64) error) error {
	for chunk := range slices.Chunk(ids, sqliteVariableLimit) {
		if err := work(chunk); err != nil {
			return err
		}
	}
	return nil
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

func int64sAsArgs(ids []int64) []any {
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	return args
}

func isNoRows(err error) bool { return errors.Is(err, sql.ErrNoRows) }

func (s *Store) TagsInUse(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT tag FROM entry_tag ORDER BY tag`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tags := []string{}
	for rows.Next() {
		var tag string
		if err := rows.Scan(&tag); err != nil {
			return nil, err
		}
		tags = append(tags, tag)
	}
	return tags, rows.Err()
}
