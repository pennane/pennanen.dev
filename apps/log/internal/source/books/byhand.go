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

type ByHand struct {
	Store *store.Store
	Sites []Site
}

type HandBook struct {
	Edition    reading.BookEdition
	Main       string
	With       []string
	Record     *finna.Record
	SameWorkAs int64
}

type Arrival string

const (
	ArrivedAsNew    Arrival = "new"
	AlreadyInTheLog Arrival = "already-in-the-log"
)

func (h *ByHand) Known(ctx context.Context) ([]store.KnownBook, error) {
	return KnownOnAnySite(ctx, h.Store, h.Sites)
}

func (h *ByHand) Add(ctx context.Context, book HandBook) (int64, Arrival, error) {
	known, err := h.Known(ctx)
	if err != nil {
		return 0, "", err
	}
	sought := ShelvedBook{Title: book.Edition.Title, ISBN: book.Edition.ISBN, Format: book.Edition.Format, Authors: append([]string{book.Main}, book.With...)}
	workID, shared, err := h.workToJoin(ctx, book.SameWorkAs)
	if err != nil {
		return 0, "", err
	}
	if itemID, found := InTheLog(sought, known); found {
		return itemID, AlreadyInTheLog, h.refuseAnotherWork(ctx, itemID, workID)
	}
	if len(shared) == 0 && reading.Normalized(book.Main) == "" {
		return 0, "", fmt.Errorf("%w: name the book's author", store.ErrInvalid)
	}
	var bookID int64
	err = h.Store.WriteBooks(ctx, func(w *store.BookWriter) error {
		if bookID, err = w.AddBook(ctx, book.Edition); err != nil {
			return err
		}
		if err := keepTheRecord(ctx, w, bookID, book.Record); err != nil {
			return err
		}
		if workID == 0 {
			if workID, err = w.NewWork(ctx, book.Edition.Title); err != nil {
				return err
			}
		}
		if err := w.Place(ctx, bookID, store.Placement{Work: workID}); err != nil {
			return err
		}
		if len(shared) > 0 {
			_, err := agreeOnCredits(ctx, w, workID)
			return err
		}
		return w.SetCredits(ctx, bookID, reading.BookCredits{Main: book.Main, With: book.With, SettledBy: reading.SettledByAP})
	})
	return bookID, ArrivedAsNew, err
}

func (h *ByHand) refuseAnotherWork(ctx context.Context, itemID, workID int64) error {
	if workID == 0 {
		return nil
	}
	placed, err := h.Store.PlacementOf(ctx, itemID)
	if err != nil || placed.Work == workID {
		return err
	}
	return fmt.Errorf("%w: book %d is already in the log as a version of another work; decide its work instead", store.ErrConflict, itemID)
}

func (h *ByHand) workToJoin(ctx context.Context, sameWorkAs int64) (int64, []reading.BookCredits, error) {
	if sameWorkAs == 0 {
		return 0, nil, nil
	}
	placed, err := h.Store.PlacementOf(ctx, sameWorkAs)
	if err != nil {
		return 0, nil, err
	}
	if placed.Work == 0 {
		return 0, nil, fmt.Errorf("%w: book %d is no version of a work yet", store.ErrInvalid, sameWorkAs)
	}
	shared, err := h.Store.CreditsOfTheWork(ctx, sameWorkAs)
	return placed.Work, shared, err
}

func keepTheRecord(ctx context.Context, w *store.BookWriter, bookID int64, found *finna.Record) error {
	if found == nil {
		return nil
	}
	key, err := w.KeyOfABook(ctx, bookID)
	if err != nil {
		return err
	}
	return w.PutClaim(ctx, record.Identity{Source: record.SourceFinna, ExternalID: key.String()}, *found)
}

type EditionShown struct {
	Standing  store.BookEditionStanding
	Edition   reading.BookEdition
	Suggested *reading.BookEdition
}

func (h *ByHand) Edition(ctx context.Context, bookID int64) (EditionShown, error) {
	rowSources := []string{}
	for _, site := range h.Sites {
		rowSources = append(rowSources, site.Row)
	}
	now, err := h.Store.EditionOf(ctx, bookID, rowSources)
	if err != nil {
		return EditionShown{}, err
	}
	shown := EditionShown{Standing: now.Standing, Edition: now.Edition}
	if now.Standing != store.EditionGuessed || len(now.Record) == 0 {
		return shown, nil
	}
	var found finna.Record
	if err := json.Unmarshal(now.Record, &found); err != nil {
		return EditionShown{}, err
	}
	if found.HasISBN(reading.ISBN13(now.Edition.ISBN)) {
		suggested := found.Edition()
		shown.Suggested = &suggested
	}
	return shown, nil
}

func (h *ByHand) Confirm(ctx context.Context, bookID int64) error {
	shown, err := h.Edition(ctx, bookID)
	if err != nil {
		return err
	}
	edition := shown.Edition
	switch {
	case shown.Suggested != nil:
		edition = *shown.Suggested
	case edition.ChosenOn == reading.EditionFromBookSite:
		edition.ChosenOn = reading.EditionConfirmed
	}
	return h.Store.ChooseEdition(ctx, bookID, edition)
}

func (h *ByHand) ChooseEdition(ctx context.Context, bookID int64, edition reading.BookEdition, found *finna.Record) error {
	return h.Store.WriteBooks(ctx, func(w *store.BookWriter) error {
		if err := w.ChooseEdition(ctx, bookID, edition); err != nil {
			return err
		}
		if found == nil {
			return forgetTheRecord(ctx, w, bookID)
		}
		return keepTheRecord(ctx, w, bookID, found)
	})
}

func forgetTheRecord(ctx context.Context, w *store.BookWriter, bookID int64) error {
	key, err := w.KeyOfABook(ctx, bookID)
	if err != nil {
		return err
	}
	return w.RemoveClaimsAbout(ctx, key, record.Identity{Source: record.SourceFinna, ExternalID: key.String()})
}

func (h *ByHand) JoinTheWorkOf(ctx context.Context, bookID, otherID int64) ([]string, error) {
	problems := []string{}
	err := h.Store.WriteBooks(ctx, func(w *store.BookWriter) error {
		from, err := worksOfBoth(ctx, w, bookID, otherID)
		if err != nil {
			return err
		}
		joined, err := w.JoinWorks(ctx, from[0], from[1])
		if err != nil {
			return err
		}
		problems = append(problems, whatGaveWay(joined.GaveWay, becauseOneWork)...)
		if joined.GoneAddress != "" {
			problems = append(problems, addressGone(joined.Title, joined.GoneAddress, joined.Address))
		}
		creditsGone, err := agreeOnCredits(ctx, w, joined.WorkID)
		problems = append(problems, creditsGone...)
		return err
	})
	return problems, err
}

func worksOfBoth(ctx context.Context, w *store.BookWriter, bookIDs ...int64) ([]int64, error) {
	works := []int64{}
	for _, bookID := range bookIDs {
		placed, err := w.PlacementOf(ctx, bookID)
		if err != nil {
			return nil, err
		}
		if placed.Work == 0 {
			return nil, fmt.Errorf("%w: book %d is no version of a work yet", store.ErrInvalid, bookID)
		}
		works = append(works, placed.Work)
	}
	return works, nil
}

func (h *ByHand) Separate(ctx context.Context, bookID int64) error {
	return h.Store.WriteBooks(ctx, func(w *store.BookWriter) error { return w.Separate(ctx, bookID) })
}

func (h *ByHand) ReadIn(ctx context.Context, bookID, collectionID int64) error {
	return h.Store.WriteBooks(ctx, func(w *store.BookWriter) error {
		placed, err := w.PlacementOf(ctx, bookID)
		if err != nil {
			return err
		}
		placed.ReadIn = collectionID
		return w.Place(ctx, bookID, placed)
	})
}

type Content struct {
	BookID int64
	Title  string
}

type story struct {
	known    int64
	untitled string
}

func aKnownWork(workID int64) story { return story{known: workID} }

func aWorkToMake(title string) story { return story{untitled: title} }

func (h *ByHand) SetContents(ctx context.Context, bookID int64, contents []Content) error {
	if _, err := h.Store.PlacementOf(ctx, bookID); err != nil {
		return err
	}
	shelf, err := h.shelf(ctx)
	if err != nil {
		return err
	}
	collection, _ := shelf.book(bookID)
	stories := make([]story, len(contents))
	for i, content := range contents {
		if stories[i], err = h.storyOf(ctx, content, collection, shelf); err != nil {
			return err
		}
	}
	return h.Store.WriteBooks(ctx, func(w *store.BookWriter) error {
		placed, err := w.PlacementOf(ctx, bookID)
		if err != nil {
			return err
		}
		placed.Contains = []int64{}
		made := map[string]int64{}
		for _, told := range stories {
			workID, alreadyMade := told.known, told.known != 0
			if !alreadyMade {
				workID, alreadyMade = made[reading.Normalized(told.untitled)]
			}
			if !alreadyMade {
				if workID, err = w.NewWork(ctx, told.untitled); err != nil {
					return err
				}
				made[reading.Normalized(told.untitled)] = workID
			}
			placed.Contains = append(placed.Contains, workID)
		}
		return w.Place(ctx, bookID, placed)
	})
}

type shelf struct {
	known   []store.KnownBook
	works   []store.Matchable
	holding map[int64][]int64
}

func (h *ByHand) shelf(ctx context.Context) (shelf, error) {
	var s shelf
	var err error
	if s.known, err = h.Known(ctx); err != nil {
		return s, err
	}
	if s.works, err = h.Store.MatchablesOfKind(ctx, kind.Work); err != nil {
		return s, err
	}
	s.holding, err = h.Store.CollectionsHolding(ctx)
	return s, err
}

func (s shelf) book(itemID int64) (store.KnownBook, bool) {
	at := slices.IndexFunc(s.known, func(book store.KnownBook) bool { return book.ItemID == itemID })
	if at < 0 {
		return store.KnownBook{}, false
	}
	return s.known[at], true
}

func (h *ByHand) storyOf(ctx context.Context, content Content, collection store.KnownBook, s shelf) (story, error) {
	switch {
	case content.BookID != 0 && content.Title == "":
		placed, err := h.Store.PlacementOf(ctx, content.BookID)
		if err != nil {
			return story{}, err
		}
		if placed.Work == 0 {
			return story{}, fmt.Errorf("%w: book %d is no version of a work yet", store.ErrInvalid, content.BookID)
		}
		return aKnownWork(placed.Work), nil
	case content.BookID == 0 && reading.Normalized(content.Title) != "":
		return s.workCalled(content.Title, collection)
	}
	return story{}, fmt.Errorf("%w: each of the contents is either a bookId or a title", store.ErrInvalid)
}

func (s shelf) workCalled(title string, collection store.KnownBook) (story, error) {
	called := []int64{}
	for _, work := range s.works {
		if slices.ContainsFunc(s.titlesOf(work), func(known string) bool { return isTheSameText(known, title) }) &&
			sharesAnAuthor(ShelvedBook{Authors: s.authorsOf(work.ItemID)}, collection) {
			called = append(called, work.ItemID)
		}
	}
	switch len(called) {
	case 0:
		return aWorkToMake(title), nil
	case 1:
		return aKnownWork(called[0]), nil
	}
	return story{}, fmt.Errorf("%w: several works are called %s; name the book instead", store.ErrInvalid, title)
}

func (s shelf) titlesOf(work store.Matchable) []string {
	titles := []string{shownText(work, kind.FieldTitle), shownText(work, kind.FieldEnglishTitle), shownText(work, kind.FieldOriginalTitle)}
	for _, book := range s.known {
		if book.WorkID == work.ItemID {
			titles = append(titles, book.Title)
		}
	}
	return titles
}

func (s shelf) authorsOf(workID int64) []string {
	authors := []string{}
	for _, book := range s.known {
		if book.WorkID == workID || slices.Contains(s.holding[workID], book.ItemID) {
			authors = append(authors, book.Authors...)
		}
	}
	return authors
}
