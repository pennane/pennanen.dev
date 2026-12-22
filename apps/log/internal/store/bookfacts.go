package store

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/world"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/verdict"
)

type MatchStanding string

const (
	MatchOpen    MatchStanding = "open"
	MatchMade    MatchStanding = "made"
	MatchRefused MatchStanding = "refused-by-ap"
)

type Matchable struct {
	ItemID     int64
	Identities []record.Identity
	Verdicts   verdict.Verdicts
	Standing   MatchStanding
	MatchedTo  string
}

func (m Matchable) Key() record.Identity { return m.Identities[0] }

func (s *Store) MatchablesOfKind(ctx context.Context, kindName string) ([]Matchable, error) {
	return matchablesWhere(ctx, s.db, `i.kind = ?`, kindName)
}

func matchablesWhere(ctx context.Context, q queryer, where string, args ...any) ([]Matchable, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT i.id, i.kind, coalesce(v.verdicts, '{}'), k.source, k.external_id, c.source IS NOT NULL
		FROM item i
		JOIN item_identity k ON k.item_id = i.id
		LEFT JOIN record_claim c ON c.source = k.source AND c.external_id = k.external_id
		LEFT JOIN item_verdict v ON v.item_id = i.id
		WHERE `+where+` ORDER BY i.id, k.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []Matchable{}
	for rows.Next() {
		var itemID int64
		var kindName, stored string
		var id record.Identity
		var claimed bool
		if err := rows.Scan(&itemID, &kindName, &stored, &id.Source, &id.ExternalID, &claimed); err != nil {
			return nil, err
		}
		k, _ := kind.Get(kindName)
		if len(found) == 0 || found[len(found)-1].ItemID != itemID {
			shown, err := verdict.DecodeVerdicts(k, json.RawMessage(stored))
			if err != nil {
				return nil, fmt.Errorf("verdicts of item %d: %w", itemID, err)
			}
			found = append(found, Matchable{ItemID: itemID, Verdicts: shown, Standing: MatchOpen})
		}
		found[len(found)-1].know(id, k.IdentitySource, claimed)
	}
	return found, rows.Err()
}

func (m *Matchable) know(id record.Identity, identitySource string, claimed bool) {
	m.Identities = append(m.Identities, id)
	switch {
	case !claimed:
	case id.Source == identitySource && m.Standing != MatchMade:
		m.Standing, m.MatchedTo = MatchMade, id.ExternalID
	case id.Source == record.SourceAP && strings.HasPrefix(id.ExternalID, matchAnswerPrefix(identitySource)) && m.Standing == MatchOpen:
		m.Standing = MatchRefused
	}
}

type BookCredit struct {
	BookID   int64
	AuthorID int64
	Type     string
}

func (s *Store) CreditsOfBooks(ctx context.Context) ([]BookCredit, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT r.from_id, r.to_id, r.type FROM relation r
		JOIN item b ON b.id = r.from_id AND b.kind = ?
		JOIN item a ON a.id = r.to_id AND a.kind = ?
		WHERE r.type IN (?, ?) ORDER BY r.from_id, r.type, r.to_id`, kind.Book, kind.Author, kind.LinkBy, kind.LinkWith)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	credits := []BookCredit{}
	for rows.Next() {
		var c BookCredit
		if err := rows.Scan(&c.BookID, &c.AuthorID, &c.Type); err != nil {
			return nil, err
		}
		credits = append(credits, c)
	}
	return credits, rows.Err()
}

type MatchOutcome string

const (
	MatchedAlone        MatchOutcome = "matched"
	MatchedAndJoined    MatchOutcome = "joined"
	MatchedButKeptApart MatchOutcome = "kept-apart"
	MatchNotOpen        MatchOutcome = "not-open"
)

type MatchResult struct {
	Outcome     MatchOutcome
	ItemID      int64
	Address     string
	GoneAddress string
	GaveWay     []GivenWay
}

type apsWord struct {
	title string
	field string
	value any
}

type GivenWay struct {
	Title string
	Field string
	Value any
	To    any
}

func (w *BookWriter) MatchWhileOpen(ctx context.Context, itemID int64, id record.Identity, data any) (MatchResult, error) {
	notOpen := MatchResult{Outcome: MatchNotOpen, ItemID: itemID}
	found, err := matchablesWhere(ctx, w.tx, `i.id = ?`, itemID)
	if err != nil || len(found) == 0 || found[0].Standing != MatchOpen {
		return notOpen, err
	}
	key := found[0].Key()
	owner, err := w.ItemOf(ctx, id)
	if errors.Is(err, ErrNotFound) || (err == nil && owner == itemID) {
		return MatchResult{Outcome: MatchedAlone, ItemID: itemID}, w.PutClaimAbout(ctx, id, key, data)
	}
	if err != nil {
		return notOpen, err
	}
	addresses, err := fixedAddresses(ctx, w.tx, itemID, owner)
	if err != nil {
		return notOpen, err
	}
	said, err := w.whatApSaidOf(ctx, itemID, owner)
	if err != nil {
		return notOpen, err
	}
	if err := w.store.matchOnto(ctx, w.tx, id, itemID); err != nil {
		return notOpen, err
	}
	result, err := w.joined(ctx, key, id, addresses)
	if err != nil || result.Outcome != MatchedAndJoined {
		return result, err
	}
	result.GaveWay, err = w.gaveWay(ctx, said, result.ItemID)
	return result, err
}

func (w *BookWriter) whatApSaidOf(ctx context.Context, itemIDs ...int64) ([]apsWord, error) {
	said := []apsWord{}
	for _, itemID := range itemIDs {
		shown, err := verdictsOf(ctx, w.tx, itemID)
		if err != nil {
			return nil, err
		}
		title, err := w.titleApKnowsItBy(ctx, itemID, shown)
		if err != nil {
			return nil, err
		}
		for _, field := range slices.Sorted(maps.Keys(shown.SourceOf)) {
			if shown.SourceOf[field] == record.SourceAP {
				said = append(said, apsWord{title: title, field: field, value: shown.Values[field]})
			}
		}
	}
	return said, nil
}

func (w *BookWriter) titleApKnowsItBy(ctx context.Context, itemID int64, shown verdict.Verdicts) (string, error) {
	versions, err := w.store.versionsMainFirst(ctx, w.tx, itemID)
	if err != nil || len(versions) == 0 {
		return verdict.Title(shown), err
	}
	main, err := verdictsOf(ctx, w.tx, versions[0])
	return verdict.Title(main), err
}

func (w *BookWriter) gaveWay(ctx context.Context, said []apsWord, itemID int64) ([]GivenWay, error) {
	shown, err := verdictsOf(ctx, w.tx, itemID)
	if err != nil {
		return nil, err
	}
	gone := []GivenWay{}
	for _, word := range said {
		if now := shown.Values[word.field]; !reflect.DeepEqual(now, word.value) {
			gone = append(gone, GivenWay{Title: word.title, Field: word.field, Value: word.value, To: now})
		}
	}
	return gone, nil
}

func fixedAddresses(ctx context.Context, q queryer, itemIDs ...int64) ([]string, error) {
	fixed := []string{}
	for _, itemID := range itemIDs {
		slug, standing, err := addressOf(ctx, q, itemID)
		if err != nil {
			return nil, err
		}
		if standing == world.SlugFixed {
			fixed = append(fixed, slug)
		}
	}
	return fixed, nil
}

func (w *BookWriter) joined(ctx context.Context, key, id record.Identity, fixedBefore []string) (MatchResult, error) {
	itemID, err := w.ItemOf(ctx, key)
	if err != nil {
		return MatchResult{}, err
	}
	holder, err := w.ItemOf(ctx, id)
	if err != nil {
		return MatchResult{}, err
	}
	if holder != itemID {
		return MatchResult{Outcome: MatchedButKeptApart, ItemID: itemID}, nil
	}
	result := MatchResult{Outcome: MatchedAndJoined, ItemID: itemID}
	if result.Address, _, err = addressOf(ctx, w.tx, itemID); err != nil {
		return result, err
	}
	for _, slug := range fixedBefore {
		if slug != result.Address {
			result.GoneAddress = slug
		}
	}
	return result, nil
}

type VersionCredits struct {
	BookID  int64
	Title   string
	Credits *reading.BookCredits
}

func (w *BookWriter) CreditsOfVersions(ctx context.Context, workID int64) ([]VersionCredits, error) {
	versions, err := w.store.versionsMainFirst(ctx, w.tx, workID)
	if err != nil {
		return nil, err
	}
	credited := make([]VersionCredits, len(versions))
	for i, bookID := range versions {
		key, err := w.store.keyOf(ctx, w.tx, bookID)
		if err != nil {
			return nil, err
		}
		var credits reading.BookCredits
		found, err := storedData(ctx, w.tx, identityOf(record.SourceBookCredits, key.String()), &credits)
		if err != nil {
			return nil, err
		}
		shown, err := verdictsOf(ctx, w.tx, bookID)
		if err != nil {
			return nil, err
		}
		credited[i].BookID, credited[i].Title = bookID, verdict.Title(shown)
		if found == present {
			credited[i].Credits = &credits
		}
	}
	return credited, nil
}

func (s *Store) versionsMainFirst(ctx context.Context, q queryer, workID int64) ([]int64, error) {
	versions, err := s.versionsLoggedThenOldestFirst(ctx, q, workID)
	if err != nil {
		return nil, err
	}
	main, err := s.chosenMainVersion(ctx, q, workID)
	if errors.Is(err, ErrNotFound) {
		return versions, nil
	}
	slices.SortStableFunc(versions, func(a, b int64) int { return cmp.Compare(mainFirst(a, main), mainFirst(b, main)) })
	return versions, err
}

var titlesOfAWork = []string{kind.FieldEnglishTitle, kind.FieldOriginalTitle}

type UncheckedTitles struct {
	WorkID        int64    `json:"workId"`
	ItemID        int64    `json:"itemId"`
	Title         string   `json:"title"`
	Authors       []string `json:"authors"`
	EnglishTitle  string   `json:"englishTitle,omitempty"`
	OriginalTitle string   `json:"originalTitle,omitempty"`
	FirstYear     string   `json:"firstYear,omitempty"`
}

func (s *Store) WorksWithUncheckedTitles(ctx context.Context) ([]UncheckedTitles, error) {
	works, err := s.MatchablesOfKind(ctx, kind.Work)
	if err != nil {
		return nil, err
	}
	unchecked := []UncheckedTitles{}
	for _, work := range works {
		if len(uncheckedAmong(work.Verdicts, titlesOfAWork)) == 0 && work.Verdicts.SourceOf[kind.FieldFirstYear] != record.SourceOpenLibrary {
			continue
		}
		versions, err := s.VersionsOf(ctx, work.ItemID)
		if err != nil {
			return nil, err
		}
		kept, err := s.firstNotDismissed(ctx, versions)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		authors, _ := kept.Verdicts.Values["authors"].([]string)
		unchecked = append(unchecked, UncheckedTitles{
			WorkID:        work.ItemID,
			ItemID:        kept.ID,
			Title:         verdict.Title(kept.Verdicts),
			Authors:       append([]string{}, authors...),
			EnglishTitle:  text(work.Verdicts.Values, kind.FieldEnglishTitle),
			OriginalTitle: text(work.Verdicts.Values, kind.FieldOriginalTitle),
			FirstYear:     text(work.Verdicts.Values, kind.FieldFirstYear),
		})
	}
	return unchecked, nil
}

func (s *Store) firstNotDismissed(ctx context.Context, bookIDs []int64) (ItemView, error) {
	for _, bookID := range bookIDs {
		book, err := s.GetItem(ctx, bookID)
		if err != nil || book.DismissedAt == "" {
			return book, err
		}
	}
	return ItemView{}, ErrNotFound
}

func uncheckedAmong(shown verdict.Verdicts, fields []string) []string {
	return slices.DeleteFunc(slices.Clone(fields), func(field string) bool {
		return text(shown.Values, field) == "" || shown.SourceOf[field] == record.SourceAP
	})
}

func (s *Store) AcceptWorkTitles(ctx context.Context, workID int64) error {
	if err := requireAWork(ctx, s.db, workID); err != nil {
		return err
	}
	shown, err := verdictsOf(ctx, s.db, workID)
	if err != nil {
		return err
	}
	accepted := map[string]any{}
	for _, field := range uncheckedAmong(shown, append([]string{kind.FieldFirstYear}, titlesOfAWork...)) {
		accepted[field] = shown.Values[field]
	}
	if len(accepted) == 0 {
		return nil
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		return s.changeOverride(ctx, tx, workID, accepted)
	})
}

func requireAWork(ctx context.Context, q queryer, itemID int64) error {
	k, err := lookupKind(ctx, q, itemID)
	if err == nil && k.Name != kind.Work {
		err = fmt.Errorf("%w: item %d is a %s, not a work", ErrInvalid, itemID, k.Name)
	}
	return err
}

func verdictsOf(ctx context.Context, q queryer, itemID int64) (verdict.Verdicts, error) {
	k, err := lookupKind(ctx, q, itemID)
	if err != nil {
		return verdict.Verdicts{}, err
	}
	var stored string
	err = q.QueryRowContext(ctx, `SELECT verdicts FROM item_verdict WHERE item_id = ?`, itemID).Scan(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return verdict.Verdicts{}, nil
	}
	if err != nil {
		return verdict.Verdicts{}, err
	}
	return verdict.DecodeVerdicts(k, json.RawMessage(stored))
}
