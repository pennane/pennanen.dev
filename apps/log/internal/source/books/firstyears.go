package books

import (
	"context"
	"slices"
	"strings"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

var finnishISBNPrefixes = []string{"978951", "978952"}

func (r *factsRun) learnFirstYears(ctx context.Context) error {
	lib, err := r.library(ctx)
	if err != nil {
		return err
	}
	notAsked := 0
	for _, work := range lib.works {
		title, author := lib.titleOfTheFirstEdition(work), lib.writerOfWork(work)
		if title == "" || author == "" || shownText(work, kind.FieldFirstYear) != "" {
			continue
		}
		if r.openLibrary.hasGivenUp() {
			notAsked++
			continue
		}
		var year string
		err := r.openLibrary.ask(ctx, func() (err error) {
			year, err = r.OpenLibrary.FirstYear(ctx, title, author)
			return err
		})
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			r.progress.Problem("Open Library had no answer for %s: %v", title, err)
			continue
		}
		if year == "" {
			continue
		}
		if err := r.keepFirstYear(ctx, work.ItemID, title, year); err != nil {
			return err
		}
	}
	if notAsked > 0 {
		r.progress.Problem("Open Library failed %d times in a row, so %d books were not asked about", failuresUntilGivingUp, notAsked)
	}
	return nil
}

func (r *factsRun) keepFirstYear(ctx context.Context, workID int64, title, year string) error {
	release := r.Store.HoldBooks()
	defer release()
	lib, err := r.library(ctx)
	if err != nil {
		return err
	}
	work, known := matchable(lib.works, workID)
	if !known || shownText(work, kind.FieldFirstYear) != "" || lib.titleOfTheFirstEdition(work) != title {
		return nil
	}
	r.write(ctx, title, CountFirstYearsFound, func(w *store.BookWriter) error {
		return w.PutClaim(ctx, record.Identity{Source: record.SourceOpenLibrary, ExternalID: work.Key().String()}, reading.OpenLibraryWork{FirstYear: year})
	})
	return nil
}

func (l *library) writerOfWork(work store.Matchable) string {
	for _, version := range l.versionsOf(work.ItemID) {
		if author, known := matchable(l.authors, l.writerOf[version.ItemID]); known {
			return shownText(author, kind.FieldTitle)
		}
	}
	return ""
}

func (l *library) titleOfTheFirstEdition(work store.Matchable) string {
	versions := l.versionsOf(work.ItemID)
	if original := shownText(work, kind.FieldOriginalTitle); original != "" && len(versions) > 0 {
		return original
	}
	for _, version := range versions {
		if l.showsNoSignOfTranslation(version) {
			return version.Title
		}
	}
	return ""
}

func (l *library) showsNoSignOfTranslation(book store.KnownBook) bool {
	isbn := isbnNow(book)
	if isbn == "" || slices.ContainsFunc(finnishISBNPrefixes, func(prefix string) bool { return strings.HasPrefix(isbn, prefix) }) {
		return false
	}
	if found, known := l.recordNow(book); known && len(found.UniformTitles)+len(found.Edition().Translators) > 0 {
		return false
	}
	return len(l.editions[book.Key.String()].Translators) == 0 && !slices.ContainsFunc(book.Rows, func(row record.Identity) bool {
		return len(l.rows[row.String()].Translators) > 0
	})
}
