package books

import (
	"context"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/source/finna"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/openlibrary"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/syncs"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/wikidata"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
)

const FactsSyncName = "book-facts"

const (
	CountOriginalTitles    = "original-titles-changed"
	CountRecordsFound      = "finna-records-found"
	CountEditionsCompleted = "editions-completed"
	CountCreditsSettled    = "credits-settled"
	CountAuthorsMatched    = "authors-matched"
	CountWorksMatched      = "works-matched"
	CountSwapsSettled      = "swaps-settled"
	CountFirstYearsFound   = "first-years-found"
)

type FinnaRecords interface {
	ByISBN(ctx context.Context, isbn13 string) ([]finna.Record, error)
}

type Works interface {
	Authors(ctx context.Context, names []string) (map[string][]string, error)
	WorksOf(ctx context.Context, authorIDs []string) ([]wikidata.Work, error)
	AuthorDetails(ctx context.Context, authorIDs []string) (map[string]wikidata.Person, error)
}

type FirstYears interface {
	FirstYear(ctx context.Context, title, author string) (string, error)
}

type Facts struct {
	Store       *store.Store
	Finna       FinnaRecords
	Wikidata    Works
	OpenLibrary FirstYears
	Sites       []Site
	Wait        func(ctx context.Context, d time.Duration) error
}

func NewFacts(s *store.Store, sites []Site) *Facts {
	return &Facts{
		Store:       s,
		Finna:       finna.NewClient(),
		Wikidata:    wikidata.NewClient(),
		OpenLibrary: openlibrary.NewClient(),
		Sites:       sites,
		Wait:        waitFor,
	}
}

func (f *Facts) Work(ctx context.Context, p *syncs.Progress) error {
	if err := f.Store.FixPublishedWorkSlugs(ctx); err != nil {
		return err
	}
	run := &factsRun{
		Facts:       f,
		progress:    p,
		finna:       catalogue{name: "Finna", wait: f.Wait},
		openLibrary: catalogue{name: "Open Library", wait: f.Wait},
		answers:     map[string][]finna.Record{},
	}
	for _, step := range []func(context.Context) error{run.learnFromFinna, run.learnFromWikidata, run.learnFirstYears, run.addressWorks} {
		if err := step(ctx); err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	return nil
}

type factsRun struct {
	*Facts
	progress    *syncs.Progress
	finna       catalogue
	openLibrary catalogue
	answers     map[string][]finna.Record
}

func (r *factsRun) noAnswer(from *catalogue, title string, err error) {
	r.progress.Problem("%s had no answer for %s: %v", from.name, title, err)
}

func (r *factsRun) gaveUp(on *catalogue, notAsked int) {
	if notAsked > 0 {
		r.progress.Problem("%s failed %d times in a row, so %d books were not asked about", on.name, failuresUntilGivingUp, notAsked)
	}
}

func (r *factsRun) addressWorks(ctx context.Context) error {
	release := r.Store.HoldBooks()
	defer release()
	return r.Store.RetitleWorkSlugs(ctx)
}

func (r *factsRun) write(ctx context.Context, title, count string, work func(w *store.BookWriter) error) {
	if err := r.Store.WriteBooks(ctx, work); err != nil {
		r.progress.Problem("%s: %v", title, err)
		return
	}
	r.progress.Add(count, 1)
	r.progress.ChangedData()
}
