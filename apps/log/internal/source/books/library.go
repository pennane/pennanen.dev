package books

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/finna"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

type library struct {
	everyBook      []store.KnownBook
	books          []store.KnownBook
	finnaTitles    map[string]reading.FinnaTitle
	works          []store.Matchable
	authors        []store.Matchable
	writerOf       map[int64]int64
	creditedOn     map[int64][]int64
	rows           map[string]reading.BookSiteRow
	editions       map[string]reading.BookEdition
	records        map[string]finna.Record
	namesAsWritten map[string]reading.AuthorName
}

func (f *Facts) library(ctx context.Context) (*library, error) {
	lib := &library{
		writerOf:       map[int64]int64{},
		creditedOn:     map[int64][]int64{},
		rows:           map[string]reading.BookSiteRow{},
		editions:       map[string]reading.BookEdition{},
		records:        map[string]finna.Record{},
		namesAsWritten: map[string]reading.AuthorName{},
		finnaTitles:    map[string]reading.FinnaTitle{},
	}
	var err error
	if lib.everyBook, err = f.booksOfAWork(ctx); err != nil {
		return nil, err
	}
	lib.books = slices.DeleteFunc(slices.Clone(lib.everyBook), func(book store.KnownBook) bool { return book.Dismissal == store.Dismissed })
	if lib.works, err = f.Store.MatchablesOfKind(ctx, kind.Work); err != nil {
		return nil, err
	}
	if lib.authors, err = f.Store.MatchablesOfKind(ctx, kind.Author); err != nil {
		return nil, err
	}
	for _, site := range f.Sites {
		if err := decodeClaims(ctx, f.Store, site.Row, func(id string) string { return record.Identity{Source: site.Row, ExternalID: id}.String() }, lib.rows); err != nil {
			return nil, err
		}
	}
	if err := decodeClaims(ctx, f.Store, record.SourceBookEdition, asItIs, lib.editions); err != nil {
		return nil, err
	}
	if err := decodeClaims(ctx, f.Store, record.SourceFinna, asItIs, lib.records); err != nil {
		return nil, err
	}
	if err := decodeClaims(ctx, f.Store, record.SourceAuthorName, asItIs, lib.namesAsWritten); err != nil {
		return nil, err
	}
	if err := decodeClaims(ctx, f.Store, record.SourceFinnaTitle, asItIs, lib.finnaTitles); err != nil {
		return nil, err
	}
	credits, err := f.Store.CreditsOfBooks(ctx)
	if err != nil {
		return nil, err
	}
	for _, credit := range credits {
		if _, kept := lib.book(credit.BookID); !kept {
			continue
		}
		if credit.Type == kind.LinkBy {
			lib.writerOf[credit.BookID] = credit.AuthorID
		}
		lib.creditedOn[credit.AuthorID] = append(lib.creditedOn[credit.AuthorID], credit.BookID)
	}
	return lib, nil
}

func asItIs(externalID string) string { return externalID }

func decodeClaims[T any](ctx context.Context, s *store.Store, source string, keyOf func(externalID string) string, into map[string]T) error {
	recorded, err := s.RecordedClaims(ctx, source)
	if err != nil {
		return err
	}
	for externalID, raw := range recorded {
		var claim T
		if err := json.Unmarshal(raw, &claim); err != nil {
			return fmt.Errorf("the claim %s:%s: %w", source, externalID, err)
		}
		into[keyOf(externalID)] = claim
	}
	return nil
}

func (f *Facts) booksOfAWork(ctx context.Context) ([]store.KnownBook, error) {
	known, err := KnownOnAnySite(ctx, f.Store, f.Sites)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(known, func(book store.KnownBook) bool { return book.WorkID == 0 }), nil
}

func KnownOnAnySite(ctx context.Context, s *store.Store, sites []Site) ([]store.KnownBook, error) {
	known, err := s.KnownBooks(ctx, "")
	if err != nil {
		return nil, err
	}
	for _, site := range sites {
		onTheSite, err := s.KnownBooks(ctx, site.Row)
		if err != nil {
			return nil, err
		}
		for _, book := range onTheSite {
			at := slices.IndexFunc(known, func(k store.KnownBook) bool { return k.ItemID == book.ItemID })
			if at >= 0 && len(known[at].Rows) == 0 {
				known[at] = book
			}
		}
	}
	return known, nil
}

func (l *library) book(itemID int64) (store.KnownBook, bool) {
	at := slices.IndexFunc(l.books, func(book store.KnownBook) bool { return book.ItemID == itemID })
	if at < 0 {
		return store.KnownBook{}, false
	}
	return l.books[at], true
}

func (l *library) versionsOf(workID int64) []store.KnownBook {
	return slices.DeleteFunc(slices.Clone(l.books), func(book store.KnownBook) bool { return book.WorkID != workID })
}

func matchable(among []store.Matchable, itemID int64) (store.Matchable, bool) {
	at := slices.IndexFunc(among, func(m store.Matchable) bool { return m.ItemID == itemID })
	if at < 0 {
		return store.Matchable{}, false
	}
	return among[at], true
}

func isbnNow(book store.KnownBook) string {
	if book.ISBN != "" {
		return reading.ISBN13(book.ISBN)
	}
	return reading.ISBN13(book.RowISBN)
}

func (l *library) recordNow(book store.KnownBook) (finna.Record, bool) {
	stored, known := l.records[book.Key.String()]
	return stored, known && stored.HasISBN(isbnNow(book))
}

func (l *library) recordsOf(workID int64) []finna.Record {
	records := []finna.Record{}
	for _, book := range l.everyBook {
		if found, known := l.recordNow(book); known && book.WorkID == workID {
			records = append(records, found)
		}
	}
	return records
}

func (l *library) finnaTitlesOf(work store.Matchable) map[record.Identity]string {
	titles := map[record.Identity]string{}
	for _, id := range work.Identities {
		if claim, known := l.finnaTitles[id.String()]; known {
			titles[titleClaimOf(id)] = claim.OriginalTitle
		}
	}
	return titles
}

func shownText(m store.Matchable, field string) string {
	value, _ := m.Verdicts.Values[field].(string)
	return value
}
