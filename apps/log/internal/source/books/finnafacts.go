package books

import (
	"cmp"
	"context"
	"reflect"
	"slices"
	"strings"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/finna"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

func (r *factsRun) learnFromFinna(ctx context.Context) error {
	if err := r.askFinna(ctx); err != nil {
		return err
	}
	release := r.Store.HoldBooks()
	defer release()
	lib, err := r.library(ctx)
	if err != nil {
		return err
	}
	r.completeEditions(ctx, lib)
	r.settleUnclearCredits(ctx, lib)
	r.settleOriginalTitles(ctx, lib)
	return nil
}

func (r *factsRun) askFinna(ctx context.Context) error {
	lib, err := r.library(ctx)
	if err != nil || r.finna.hasGivenUp() {
		return err
	}
	notAsked := 0
	for _, book := range lib.books {
		isbn := isbnNow(book)
		if _, known := lib.recordNow(book); known || isbn == "" {
			continue
		}
		if _, answered := r.answers[isbn]; !answered {
			if r.finna.hasGivenUp() {
				notAsked++
				continue
			}
			err := r.finna.ask(ctx, func() (err error) {
				r.answers[isbn], err = r.Finna.ByISBN(ctx, isbn)
				return err
			})
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				r.noAnswer(&r.finna, book.Title, err)
			}
		}
		if err := r.keepRecord(ctx, book.ItemID, isbn, r.answers[isbn]); err != nil {
			return err
		}
	}
	r.gaveUp(&r.finna, notAsked)
	return nil
}

func (r *factsRun) keepRecord(ctx context.Context, bookID int64, isbn string, records []finna.Record) error {
	if len(records) == 0 {
		return nil
	}
	release := r.Store.HoldBooks()
	defer release()
	lib, err := r.library(ctx)
	if err != nil {
		return err
	}
	book, kept := lib.book(bookID)
	if !kept || isbnNow(book) != isbn {
		return nil
	}
	found, fits := recordOfTheBook(book, records)
	if !fits {
		return nil
	}
	r.write(ctx, book.Title, CountRecordsFound, func(w *store.BookWriter) error {
		return w.PutClaim(ctx, record.Identity{Source: record.SourceFinna, ExternalID: book.Key.String()}, found)
	})
	return nil
}

func recordOfTheBook(book store.KnownBook, records []finna.Record) (finna.Record, bool) {
	fitting := recordsWithoutARivalTitle(recordsOfTheBook(book, records))
	if len(fitting) == 0 {
		return finna.Record{}, false
	}
	return slices.MaxFunc(fitting, func(a, b finna.Record) int {
		return cmp.Or(cmp.Compare(originalTitlesIn(a), originalTitlesIn(b)), cmp.Compare(detailsIn(a.Edition()), detailsIn(b.Edition())))
	}), true
}

func recordsOfTheBook(book store.KnownBook, records []finna.Record) []finna.Record {
	titledSo := recordsWhere(records, func(r finna.Record) bool { return titlesAgree(r.Title, book.Title) })
	if len(titledSo) > 0 {
		return titledSo
	}
	sameWriter := recordsWhere(records, func(r finna.Record) bool { return isWrittenByItsAuthors(r, book) })
	if slices.ContainsFunc(sameWriter, func(r finna.Record) bool { return !isTheSameText(r.Title, sameWriter[0].Title) }) {
		return nil
	}
	return sameWriter
}

func recordsWithoutARivalTitle(records []finna.Record) []finna.Record {
	if finna.OriginalTitleAmong(records) != "" {
		return records
	}
	return recordsWhere(records, func(r finna.Record) bool { return len(r.UniformTitles) == 0 })
}

func recordsWhere(records []finna.Record, keep func(finna.Record) bool) []finna.Record {
	return slices.DeleteFunc(slices.Clone(records), func(r finna.Record) bool { return !keep(r) })
}

func isWrittenByItsAuthors(r finna.Record, book store.KnownBook) bool {
	writers := r.LeadingWriters()
	return slices.ContainsFunc(slices.Concat(book.RowAuthors, book.Authors), func(author string) bool { return matchesAnyOf(writers, author) })
}

func originalTitlesIn(r finna.Record) int {
	return min(len(finna.OriginalTitleAmong([]finna.Record{r})), 1)
}

func (r *factsRun) settleOriginalTitles(ctx context.Context, lib *library) {
	for _, work := range lib.works {
		wanted := finna.OriginalTitleAmong(lib.recordsOf(work.ItemID))
		standing := lib.finnaTitlesOf(work)
		key := titleClaimOf(work.Key())
		if _, isOnTheKey := standing[key]; len(standing) == 0 && wanted == "" ||
			len(standing) == 1 && isOnTheKey && standing[key] == wanted {
			continue
		}
		r.write(ctx, shownText(work, kind.FieldTitle), CountOriginalTitles, func(w *store.BookWriter) error {
			if err := withdrawTitles(ctx, w, work, standing, wanted); err != nil || wanted == "" {
				return err
			}
			return w.PutClaim(ctx, key, reading.FinnaTitle{OriginalTitle: wanted})
		})
	}
}

func titleClaimOf(work record.Identity) record.Identity {
	return record.Identity{Source: record.SourceFinnaTitle, ExternalID: work.String()}
}

func withdrawTitles(ctx context.Context, w *store.BookWriter, work store.Matchable, standing map[record.Identity]string, wanted string) error {
	gone := []record.Identity{}
	for id, title := range standing {
		if wanted == "" || id != titleClaimOf(work.Key()) {
			gone = append(gone, id)
		}
		if !isTheSameText(title, wanted) {
			for _, known := range work.Identities {
				gone = append(gone, record.Identity{Source: record.SourceOpenLibrary, ExternalID: known.String()})
			}
		}
	}
	return w.RemoveClaimsAbout(ctx, work.Key(), gone...)
}

func titlesAgree(a, b string) bool {
	one, other := reading.Normalized(a), reading.Normalized(b)
	return one != "" && other != "" && (strings.HasPrefix(one+" ", other+" ") || strings.HasPrefix(other+" ", one+" "))
}

func detailsIn(edition reading.BookEdition) int {
	details := min(len(edition.Translators), 1)
	for _, detail := range []string{edition.Publisher, edition.Year} {
		details += min(len(detail), 1)
	}
	return details + min(edition.Pages, 1)
}

func (r *factsRun) completeEditions(ctx context.Context, lib *library) {
	for _, book := range lib.books {
		edition, chosen := lib.editions[book.Key.String()]
		if !chosen || edition.ChosenOn != reading.EditionFromBookSite || !isTheSameISBN(edition.ISBN, isbnNow(book)) {
			continue
		}
		found, known := lib.recordNow(book)
		if !known {
			continue
		}
		complete := completedBy(edition, found.Edition())
		if reflect.DeepEqual(complete, edition) {
			continue
		}
		r.write(ctx, book.Title, CountEditionsCompleted, func(w *store.BookWriter) error {
			return w.PutClaim(ctx, record.Identity{Source: record.SourceBookEdition, ExternalID: book.Key.String()}, complete)
		})
	}
}

func completedBy(edition, found reading.BookEdition) reading.BookEdition {
	if len(found.Translators) > 0 {
		edition.Translators = found.Translators
	}
	edition.Publisher = cmp.Or(found.Publisher, edition.Publisher)
	edition.Year = cmp.Or(found.Year, edition.Year)
	edition.Pages = cmp.Or(found.Pages, edition.Pages)
	return edition
}

func (r *factsRun) settleUnclearCredits(ctx context.Context, lib *library) {
	for _, book := range lib.books {
		if _, state := SettledCredits(book.RowAuthors); state != CreditsUnclear || len(book.RowAuthors) == 0 {
			continue
		}
		found, known := lib.recordNow(book)
		if !known {
			continue
		}
		credits, state := CreditsFromRecord(book.RowAuthors, found)
		if state == CreditsUnclear {
			continue
		}
		r.settleCredits(ctx, book, credits)
	}
}

func (r *factsRun) settleCredits(ctx context.Context, book store.KnownBook, credits reading.BookCredits) {
	standing, err := r.Store.CreditsOfTheWork(ctx, book.ItemID)
	if err != nil {
		r.progress.Problem("%s: %v", book.Title, err)
		return
	}
	if slices.ContainsFunc(standing, isSettledBeyondTheImport) {
		return
	}
	r.write(ctx, book.Title, CountCreditsSettled, func(w *store.BookWriter) error { return w.SetCredits(ctx, book.ItemID, credits) })
}
