package store

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/verdict"
)

type EntryScope string

const (
	EveryEntry    EntryScope = ""
	RankedEntries EntryScope = "ranked"
)

func (s *Store) ListEntries(ctx context.Context, kindName string, dismissal DismissalChange, scope EntryScope) ([]ItemView, error) {
	which := shownItems
	switch dismissal {
	case "":
	case Dismissed:
		which = dismissedItems
	default:
		return nil, fmt.Errorf("%w: dismissal filter takes %q", ErrInvalid, Dismissed)
	}
	k, known := kind.Get(kindName)
	if !known {
		return nil, fmt.Errorf("%w: unknown kind %q", ErrInvalid, kindName)
	}
	inScope, scopeArgs, err := entryScopeWhere(k, scope)
	if err != nil {
		return nil, err
	}
	pictures := k.Pictures()
	shown := []string{"json_extract(v.verdicts, '$.values." + kind.FieldTitle + "')"}
	for _, picture := range pictures {
		shown = append(shown, "json_extract(v.verdicts, '$.values."+picture.Key+"')")
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT i.id, i.slug, st.status, e.visibility, `+strings.Join(shown, ", ")+`
		FROM item i
		JOIN entry e ON e.item_id = i.id
		JOIN entry_status st ON st.item_id = i.id
		LEFT JOIN item_verdict v ON v.item_id = i.id
		WHERE `+which+` AND i.kind = ? AND st.status != ?`+inScope+`
		ORDER BY coalesce(e.updated_at, i.created_at) DESC, i.id DESC`, append([]any{kindName, kind.Untriaged}, scopeArgs...)...)
	if err != nil {
		return nil, err
	}
	var views []ItemView
	for rows.Next() {
		v := ItemView{Kind: kindName, Verdicts: verdict.Verdicts{Values: map[string]any{}, SourceOf: map[string]string{}}}
		entry := Entry{Scores: map[string]string{}, ReadScores: map[string]string{}, Tags: []string{}, TagsFromRules: map[string]string{}}
		var visibility string
		values := make([]sql.NullString, 1+len(pictures))
		into := []any{&v.ID, &v.Slug, &entry.Status, &visibility}
		for i := range values {
			into = append(into, &values[i])
		}
		if err := rows.Scan(into...); err != nil {
			rows.Close()
			return nil, err
		}
		entry.Visibility = Visibility(visibility)
		v.Entry = &entry
		keys := append([]string{kind.FieldTitle}, picturesKeys(pictures)...)
		for i, value := range values {
			if value.Valid {
				v.Verdicts.Values[keys[i]] = value.String
			}
		}
		views = append(views, v)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	ids := make([]int64, len(views))
	byID := map[int64]*ItemView{}
	for i := range views {
		ids[i] = views[i].ID
		byID[views[i].ID] = &views[i]
	}
	if err := s.attachScoresAndTags(ctx, ids, byID); err != nil {
		return nil, err
	}
	sources, err := s.readAxisSources(ctx)
	if err != nil {
		return nil, err
	}
	readings, err := s.readingsByItemFrom(ctx, byID, sources)
	if err != nil {
		return nil, err
	}
	if err := s.attachReadScores(ctx, readings, byID); err != nil {
		return nil, err
	}
	if err := s.attachRanks(ctx, views); err != nil {
		return nil, err
	}
	return views, nil
}

func entryScopeWhere(k kind.Kind, scope EntryScope) (string, []any, error) {
	switch scope {
	case EveryEntry:
		return "", nil, nil
	case RankedEntries:
		return " AND EXISTS (SELECT 1 FROM score s WHERE s.item_id = i.id AND s.axis = ? AND s.position IS NOT NULL)", []any{k.RankedAxis}, nil
	default:
		return "", nil, fmt.Errorf("%w: entries take only %q", ErrInvalid, RankedEntries)
	}
}

func picturesKeys(pictures []kind.PictureField) []string {
	keys := make([]string, len(pictures))
	for i, picture := range pictures {
		keys[i] = picture.Key
	}
	return keys
}

func (s *Store) readAxisSources(ctx context.Context) ([]string, error) {
	axes, err := s.Axes(ctx)
	if err != nil {
		return nil, err
	}
	sources := []string{}
	for _, axis := range axes {
		if axis.Sort() != OwnAxis {
			sources = append(sources, axis.Reading.Source)
		}
	}
	return slices.Compact(slices.Sorted(slices.Values(sources))), nil
}
