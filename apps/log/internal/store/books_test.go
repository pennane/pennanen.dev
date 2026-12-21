package store_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

type shelf struct {
	t   *testing.T
	ctx context.Context
	s   *store.Store
	d   *sql.DB
}

func newShelf(t *testing.T) *shelf {
	t.Helper()
	s, d := openStoreWithDB(t)
	return &shelf{t: t, ctx: context.Background(), s: s, d: d}
}

func (f *shelf) put(source, externalID string, claim any) int64 {
	f.t.Helper()
	id, err := knowItem(f.ctx, f.s, record.Identity{Source: source, ExternalID: externalID}, claim)
	if err != nil {
		f.t.Fatalf("put %s:%s: %v", source, externalID, err)
	}
	return id
}

func (f *shelf) work(key string) int64 {
	f.t.Helper()
	return f.put(record.SourceBookWork, key, reading.BookWork{Title: "Work " + key})
}

func (f *shelf) unloggedVersion(key, work string) int64 {
	f.t.Helper()
	book := f.put(record.SourceStoryGraph, key, reading.BookSiteRow{Title: "Book " + key})
	f.put(record.SourceBookVersion, "storygraph:"+key, reading.BookVersion{Work: "book-work:" + work})
	return book
}

func (f *shelf) version(key, work string) int64 {
	f.t.Helper()
	book := f.unloggedVersion(key, work)
	f.change(book, store.EntryChange{Status: ptr(kind.Read), Visibility: ptr(store.Private)})
	return book
}

func (f *shelf) change(itemID int64, change store.EntryChange) {
	f.t.Helper()
	if err := f.s.ChangeEntry(f.ctx, itemID, change); err != nil {
		f.t.Fatal(err)
	}
}

func (f *shelf) rate(itemID int64, division string) {
	f.t.Helper()
	f.change(itemID, store.EntryChange{Scores: map[string]*string{kind.Prestige: &division}})
}

func (f *shelf) makeMain(bookID int64) {
	f.t.Helper()
	if err := f.s.SetMainVersion(f.ctx, bookID); err != nil {
		f.t.Fatal(err)
	}
}

func (f *shelf) view(itemID int64) store.ItemView {
	f.t.Helper()
	v, err := f.s.GetItem(f.ctx, itemID)
	if err != nil {
		f.t.Fatal(err)
	}
	return v
}

func (f *shelf) wantVersions(workID int64, want ...int64) {
	f.t.Helper()
	got, err := f.s.VersionsOf(f.ctx, workID)
	if err != nil {
		f.t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		f.t.Errorf("versions of %d = %v, want %v", workID, got, want)
	}
}

func (f *shelf) wantPlaces(division string, want ...int64) {
	f.t.Helper()
	rows, err := f.d.Query(`SELECT item_id, position FROM score WHERE axis = ? AND division = ? AND position IS NOT NULL ORDER BY position`, kind.Prestige, division)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	got := []int64{}
	for rows.Next() {
		var itemID int64
		var position int
		if err := rows.Scan(&itemID, &position); err != nil {
			f.t.Fatal(err)
		}
		if position != len(got) {
			f.t.Errorf("item %d sits at %d in %s, want %d: a gap", itemID, position, division, len(got))
		}
		got = append(got, itemID)
	}
	if !slices.Equal(got, want) {
		f.t.Errorf("places in %s = %v, want %v", division, got, want)
	}
}

func (f *shelf) wantTierWithoutPlace(itemID int64, division string) {
	f.t.Helper()
	entry := f.view(itemID).Entry
	if entry.Scores[kind.Prestige] != division || entry.Rank != 0 {
		f.t.Errorf("item %d is in %q at rank %d, want %q without a rank", itemID, entry.Scores[kind.Prestige], entry.Rank, division)
	}
}

func (f *shelf) wantWaitingForAScore(want ...int64) {
	f.t.Helper()
	filter := store.ItemFilter{Kind: kind.Book, Needs: store.NeedsScore}
	views, err := f.s.ListItems(f.ctx, filter)
	if err != nil {
		f.t.Fatal(err)
	}
	count, err := f.s.CountItems(f.ctx, filter)
	if err != nil {
		f.t.Fatal(err)
	}
	got := []int64{}
	for _, v := range views {
		got = append(got, v.ID)
	}
	slices.Sort(got)
	if count != len(got) || !slices.Equal(got, want) {
		f.t.Errorf("%v wait for a score, counted %d, want %v", got, count, want)
	}
}

func (f *shelf) mainVersionClaims() map[string]reading.MainVersion {
	f.t.Helper()
	recorded, err := f.s.RecordedClaims(f.ctx, record.SourceMainVersion)
	if err != nil {
		f.t.Fatal(err)
	}
	claims := map[string]reading.MainVersion{}
	for externalID, raw := range recorded {
		var claim reading.MainVersion
		if err := json.Unmarshal(raw, &claim); err != nil {
			f.t.Fatal(err)
		}
		claims[externalID] = claim
	}
	return claims
}

func (f *shelf) foldOntoOneWikidataWork(workIDs ...int64) {
	f.t.Helper()
	shared := record.Identity{Source: record.SourceWikidata, ExternalID: "Q1"}
	f.put(shared.Source, shared.ExternalID, reading.WikidataWork{EnglishTitle: "The Metamorphosis"})
	for _, workID := range workIDs {
		if err := f.s.MatchOnto(f.ctx, shared, workID); err != nil {
			f.t.Fatal(err)
		}
	}
}

func TestAGuessedEditionGivesOnlyItsTitle(t *testing.T) {
	f := newShelf(t)
	book := f.put(record.SourceStoryGraph, "k1", reading.BookSiteRow{Title: "Rutto", ISBN: "9789511111111", Format: reading.FormatPrint, Authors: []string{"Albert Camus"}, Translators: []string{"Juha Mannerkorpi"}})

	want := map[string]any{"title": "Rutto", "format": "print"}
	if got := f.view(book).Verdicts.Values; !reflect.DeepEqual(got, want) {
		t.Errorf("fields = %v, want %v", got, want)
	}
}

func TestAChosenEditionReplacesTheGuess(t *testing.T) {
	f := newShelf(t)
	book := f.put(record.SourceStoryGraph, "k1", reading.BookSiteRow{Title: "The Plague"})
	f.put(record.SourceBookEdition, "storygraph:k1", reading.BookEdition{Title: "Rutto", Publisher: "Otava", Pages: 299, ChosenOn: reading.EditionFromFinna})

	verdicts := f.view(book).Verdicts
	for field, want := range map[string]any{"title": "Rutto", "publisher": "Otava", "pages": int64(299)} {
		if verdicts.Values[field] != want || verdicts.SourceOf[field] != record.SourceBookEdition {
			t.Errorf("%s = %v from %q, want %v", field, verdicts.Values[field], verdicts.SourceOf[field], want)
		}
	}
}

func TestTwoNamesOfOneAuthorFold(t *testing.T) {
	f := newShelf(t)
	first := f.put(record.SourceAuthorName, "fedor dostojevski", reading.AuthorName{Name: "Fedor Dostojevski"})
	second := f.put(record.SourceAuthorName, "fyodor dostoevsky", reading.AuthorName{Name: "Fyodor Dostoevsky"})
	book := f.put(record.SourceStoryGraph, "k1", reading.BookSiteRow{Title: "Idiootti"})
	f.put(record.SourceBookCredits, "storygraph:k1", reading.BookCredits{Main: "Fyodor Dostoevsky", SettledBy: reading.SettledByImport})
	if first == second {
		t.Fatal("two names are one author before they are matched")
	}

	known := record.Identity{Source: record.SourceWikidataAuthor, ExternalID: "Q991"}
	f.put(known.Source, known.ExternalID, reading.WikidataAuthor{Name: "Fyodor Dostoevsky", Born: "1821-11-11"})
	for _, author := range []int64{first, second} {
		if err := f.s.MatchOnto(f.ctx, known, author); err != nil {
			t.Fatal(err)
		}
	}

	var authors int
	if err := f.d.QueryRow(`SELECT count(*) FROM item WHERE kind = ?`, kind.Author).Scan(&authors); err != nil {
		t.Fatal(err)
	}
	creators, err := f.s.CreatorsOf(f.ctx, book)
	if err != nil {
		t.Fatal(err)
	}
	if authors != 1 || !slices.Equal(creators, []int64{first}) {
		t.Errorf("%d authors, the book is by %v, want one author %d", authors, creators, first)
	}
	if born := f.view(first).Verdicts.Values["born"]; born != "1821-11-11" {
		t.Errorf("born = %v", born)
	}
}

func TestSettingAStatusSurvivesAnEditionChange(t *testing.T) {
	f := newShelf(t)
	f.work("w1")
	book := f.version("k1", "w1")
	f.rate(book, "a")
	f.change(book, store.EntryChange{Prose: ptr("cold")})
	before := f.view(book)

	f.put(record.SourceBookEdition, "storygraph:k1", reading.BookEdition{Title: "Rutto", Publisher: "Otava", ChosenOn: reading.EditionTyped})

	after := f.view(book)
	if !reflect.DeepEqual(after.Entry, before.Entry) {
		t.Errorf("entry = %+v, want %+v", after.Entry, before.Entry)
	}
	if after.Verdicts.Values["title"] != "Rutto" || after.Slug != before.Slug {
		t.Errorf("title %v, slug %s", after.Verdicts.Values["title"], after.Slug)
	}
}

func TestVersionsInheritTheTitlesOfTheirWork(t *testing.T) {
	f := newShelf(t)
	work := f.work("w1")
	print, audio := f.version("k1", "w1"), f.version("k2", "w1")
	f.rate(print, "a")
	f.change(audio, store.EntryChange{Status: ptr(kind.Dropped)})
	if err := f.s.ChangeOverride(f.ctx, work, map[string]any{kind.FieldEnglishTitle: "The Metamorphosis"}); err != nil {
		t.Fatal(err)
	}

	for _, book := range []int64{print, audio} {
		verdicts := f.view(book).Verdicts
		if verdicts.Values[kind.FieldEnglishTitle] != "The Metamorphosis" || verdicts.SourceOf[kind.FieldEnglishTitle] != kind.InheritedSource(kind.LinkVersionOf) {
			t.Errorf("english title of %d = %v from %q", book, verdicts.Values[kind.FieldEnglishTitle], verdicts.SourceOf[kind.FieldEnglishTitle])
		}
	}
	if f.view(print).Verdicts.Values["title"] != "Book k1" || f.view(audio).Verdicts.Values["title"] != "Book k2" {
		t.Error("a version lost its own title")
	}
	if printed, heard := f.view(print).Entry, f.view(audio).Entry; printed.Status != kind.Read || heard.Status != kind.Dropped || len(heard.Scores) != 0 {
		t.Errorf("entries run together: %+v and %+v", printed, heard)
	}
}

func TestTwoWorksOnOneWikidataWorkFoldAndKeepTheirVersions(t *testing.T) {
	f := newShelf(t)
	first, second := f.work("w1"), f.work("w2")
	finnish, english := f.version("k1", "w1"), f.version("k2", "w2")

	f.foldOntoOneWikidataWork(first, second)

	f.wantVersions(first, finnish, english)
	if _, err := f.s.GetItem(f.ctx, second); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("the second work is still there: %v", err)
	}
	for _, book := range []int64{finnish, english} {
		if got := f.view(book).Verdicts.Values[kind.FieldEnglishTitle]; got != "The Metamorphosis" {
			t.Errorf("english title of %d = %v", book, got)
		}
	}
}

func TestTheFirstRatedVersionBecomesMain(t *testing.T) {
	f := newShelf(t)
	work := f.work("w1")
	older, newer := f.version("k1", "w1"), f.version("k2", "w1")
	f.rate(newer, "b")
	f.rate(older, "s")

	f.wantVersions(work, newer, older)
	want := map[string]reading.MainVersion{"book-work:w1": {Book: "storygraph:k2", ChosenBy: reading.MainByFirstRating}}
	if got := f.mainVersionClaims(); !reflect.DeepEqual(got, want) {
		t.Errorf("main versions = %v, want %v", got, want)
	}
}

func TestAVersionPlacedByComparingIsRatedToo(t *testing.T) {
	f := newShelf(t)
	work := f.work("w1")
	older, newer := f.version("k1", "w1"), f.version("k2", "w1")
	for _, book := range []int64{newer, older} {
		if err := f.s.Place(f.ctx, book, "a", 0); err != nil {
			t.Fatal(err)
		}
	}

	f.wantVersions(work, newer, older)
	f.wantPlaces("a", newer)
	f.wantTierWithoutPlace(older, "a")
}

func TestWithoutARatingTheOldestShownVersionIsMain(t *testing.T) {
	f := newShelf(t)
	work := f.work("w1")
	dismissed, hidden, shown, newest := f.version("k1", "w1"), f.version("k2", "w1"), f.version("k3", "w1"), f.version("k4", "w1")
	f.change(dismissed, store.EntryChange{Dismissal: ptr(store.Dismissed)})
	f.wantVersions(work, hidden, shown, newest, dismissed)

	f.change(shown, store.EntryChange{Visibility: ptr(store.Public)})
	f.change(newest, store.EntryChange{Visibility: ptr(store.Public)})
	f.wantVersions(work, shown, hidden, newest, dismissed)
	if claims := f.mainVersionClaims(); len(claims) != 0 {
		t.Errorf("an unrated work has a chosen main version: %v", claims)
	}
}

func TestAVersionThatIsNotMainHasATierButNoPlace(t *testing.T) {
	f := newShelf(t)
	f.work("w1")
	f.work("w2")
	main, other, lone := f.version("k1", "w1"), f.version("k2", "w1"), f.version("k3", "w2")
	f.rate(main, "a")
	f.rate(other, "a")
	f.rate(lone, "a")

	f.wantPlaces("a", main, lone)
	f.wantTierWithoutPlace(other, "a")
	f.rate(other, "s")
	f.wantPlaces("s")
	f.wantTierWithoutPlace(other, "s")

	ranked, err := f.s.ListEntries(f.ctx, kind.Book, "", store.RankedEntries)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range ranked {
		if v.ID == other {
			t.Error("a version that is not main is compared against")
		}
	}
	if len(ranked) != 2 || f.view(main).Entry.Rank != 1 || f.view(lone).Entry.Rank != 2 {
		t.Errorf("%d ranked, main at %d, lone at %d", len(ranked), f.view(main).Entry.Rank, f.view(lone).Entry.Rank)
	}
}

func TestOnlyOneVersionOfAWorkWaitsForAScore(t *testing.T) {
	f := newShelf(t)
	f.work("w1")
	f.work("w2")
	wanted, older, newer, lone := f.version("k1", "w1"), f.version("k2", "w1"), f.version("k3", "w1"), f.version("k4", "w2")
	f.change(wanted, store.EntryChange{Status: ptr(kind.Want)})

	f.wantWaitingForAScore(older, lone)
	f.makeMain(newer)
	f.wantWaitingForAScore(newer, lone)
	f.rate(newer, "a")
	f.wantWaitingForAScore(lone)
}

func TestSwitchingMainMovesThePlace(t *testing.T) {
	f := newShelf(t)
	work := f.work("w1")
	f.work("w2")
	f.work("w3")
	old, next, second, third := f.version("k1", "w1"), f.version("k2", "w1"), f.version("k3", "w2"), f.version("k4", "w3")
	for _, book := range []int64{old, second, third, next} {
		f.rate(book, "a")
	}
	f.wantPlaces("a", old, second, third)

	f.makeMain(next)

	f.wantVersions(work, next, old)
	f.wantPlaces("a", second, third, next)
	f.wantTierWithoutPlace(old, "a")
	if err := f.s.Place(f.ctx, old, "a", 0); err != nil {
		t.Fatal(err)
	}
	f.wantPlaces("a", second, third, next)
}

func TestSwitchingToAnUnratedVersionLeavesTheWorkUnranked(t *testing.T) {
	f := newShelf(t)
	f.work("w1")
	old, next := f.version("k1", "w1"), f.version("k2", "w1")
	f.rate(old, "a")
	f.makeMain(next)

	f.wantPlaces("a")
	f.wantTierWithoutPlace(old, "a")
	f.rate(next, "b")
	f.wantPlaces("b", next)
}

func TestOnlyAVersionOfAWorkCanBeMain(t *testing.T) {
	f := newShelf(t)
	work := f.work("w1")
	alone := f.put(record.SourceStoryGraph, "k1", reading.BookSiteRow{Title: "Alone"})
	for _, itemID := range []int64{work, alone} {
		if err := f.s.SetMainVersion(f.ctx, itemID); !errors.Is(err, store.ErrInvalid) {
			t.Errorf("item %d: %v", itemID, err)
		}
	}
	if err := f.s.SetMainVersion(f.ctx, 999); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a missing item: %v", err)
	}
}

func TestFoldedWorksKeepOneMainAndOnePlace(t *testing.T) {
	for _, c := range []struct {
		name     string
		before   func(f *shelf, first, second int64)
		mainWins func(first, second int64) int64
	}{
		{"the older first rating", func(f *shelf, first, second int64) {
			if _, err := f.d.Exec(`UPDATE record_claim SET changed_at = '2020-01-01T00:00:00Z' WHERE source = ? AND external_id = 'book-work:w2'`, record.SourceMainVersion); err != nil {
				f.t.Fatal(err)
			}
		}, func(first, second int64) int64 { return second }},
		{"ap's choice before an older rating", func(f *shelf, first, second int64) {
			f.makeMain(first)
			if _, err := f.d.Exec(`UPDATE record_claim SET changed_at = '2020-01-01T00:00:00Z' WHERE source = ? AND external_id = 'book-work:w2'`, record.SourceMainVersion); err != nil {
				f.t.Fatal(err)
			}
		}, func(first, second int64) int64 { return first }},
		{"ap's newest choice", func(f *shelf, first, second int64) {
			f.makeMain(first)
			f.makeMain(second)
			if _, err := f.d.Exec(`UPDATE record_claim SET changed_at = '2020-01-01T00:00:00Z' WHERE source = ? AND external_id = 'book-work:w1'`, record.SourceMainVersion); err != nil {
				f.t.Fatal(err)
			}
		}, func(first, second int64) int64 { return second }},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newShelf(t)
			firstWork, secondWork := f.work("w1"), f.work("w2")
			f.work("w3")
			first, second, bystander := f.version("k1", "w1"), f.version("k2", "w2"), f.version("k3", "w3")
			for _, book := range []int64{first, second, bystander} {
				f.rate(book, "a")
			}
			c.before(f, first, second)

			f.foldOntoOneWikidataWork(firstWork, secondWork)

			main := c.mainWins(first, second)
			other := first + second - main
			f.wantVersions(firstWork, main, other)
			f.wantPlaces("a", main, bystander)
			f.wantTierWithoutPlace(other, "a")

			f.makeMain(other)
			f.wantVersions(firstWork, other, main)
			f.wantPlaces("a", bystander, other)
		})
	}
}

func TestABookMovedToAnotherWorkTakesItsPlaceAlong(t *testing.T) {
	f := newShelf(t)
	firstWork, secondWork := f.work("w1"), f.work("w2")
	moved, left, there := f.version("k1", "w1"), f.version("k2", "w1"), f.version("k3", "w2")
	for _, book := range []int64{moved, left, there} {
		f.rate(book, "a")
	}
	f.wantPlaces("a", moved, there)

	f.put(record.SourceBookVersion, "storygraph:k1", reading.BookVersion{Work: "book-work:w2"})

	f.wantVersions(firstWork, left)
	f.wantVersions(secondWork, there, moved)
	f.wantPlaces("a", there, left)
	f.wantTierWithoutPlace(moved, "a")

	aloneWork := f.work("w3")
	f.put(record.SourceBookVersion, "storygraph:k1", reading.BookVersion{Work: "book-work:w3"})
	f.wantVersions(aloneWork, moved)
	f.wantPlaces("a", there, left, moved)
}

func (f *shelf) publicBooks(among store.Among) []int64 {
	f.t.Helper()
	order, err := f.s.PublicOrder(f.ctx, kind.Book, among)
	if err != nil {
		f.t.Fatal(err)
	}
	return order
}

func TestAPublicListHoldsAWorkOnce(t *testing.T) {
	f := newShelf(t)
	f.work("w1")
	oldest, main, newest := f.version("k1", "w1"), f.version("k2", "w1"), f.version("k3", "w1")
	for _, book := range []int64{oldest, main, newest} {
		f.change(book, store.EntryChange{Visibility: ptr(store.Public)})
	}
	if got := f.publicBooks(store.Listed); !slices.Equal(got, []int64{oldest}) {
		t.Errorf("before a rating the list holds %v, want the oldest %d", got, oldest)
	}

	f.rate(main, "a")
	f.rate(oldest, "s")
	for name, among := range map[string]store.Among{"everything": store.Everything, "listed": store.Listed, "tiered": store.Tiered} {
		if got := f.publicBooks(among); !slices.Equal(got, []int64{main}) {
			t.Errorf("%s holds %v, want the main version %d", name, got, main)
		}
	}
	everyKind, err := f.s.PublicItems(f.ctx, "", store.Everything, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(everyKind) != 1 || everyKind[0].ID != main {
		t.Errorf("every kind together holds %d items, want the main version alone", len(everyKind))
	}

	f.change(main, store.EntryChange{Visibility: ptr(store.Private)})
	if got := f.publicBooks(store.Listed); !slices.Equal(got, []int64{oldest}) {
		t.Errorf("with a private main version the list holds %v, want the oldest shown %d", got, oldest)
	}
	f.wantTierWithoutPlace(oldest, "s")
}

func TestAnUnratedMainVersionKeepsItsWorkOutOfTheTiers(t *testing.T) {
	f := newShelf(t)
	f.work("w1")
	rated, main := f.version("k1", "w1"), f.version("k2", "w1")
	f.change(rated, store.EntryChange{Visibility: ptr(store.Public)})
	f.change(main, store.EntryChange{Visibility: ptr(store.Public)})
	f.rate(rated, "a")
	f.makeMain(main)

	if got := f.publicBooks(store.Tiered); len(got) != 0 {
		t.Errorf("tiers hold %v, want nothing", got)
	}
}

func TestAReadAuthorShowsAndAPrivateBookDoesNot(t *testing.T) {
	f := newShelf(t)
	f.work("w1")
	f.version("k1", "w1")
	author := f.put(record.SourceAuthorName, "albert camus", reading.AuthorName{Name: "Albert Camus"})
	f.change(author, store.EntryChange{Status: ptr(kind.Read)})

	public, err := f.s.KindsWithSomethingPublic(f.ctx)
	if err != nil || !slices.Equal(public, []string{kind.Author}) {
		t.Errorf("public kinds = %v, %v", public, err)
	}
	for name, want := range map[string][]string{kind.Book: {kind.Reading, kind.Read, kind.Dropped}, kind.Author: {kind.Reading, kind.Read}} {
		if k, _ := kind.Get(name); !slices.Equal(k.StatusesShown, want) {
			t.Errorf("%s shows %v, want %v", name, k.StatusesShown, want)
		}
	}
}

func TestAWorkIsKnownButNeverLoggedOrListed(t *testing.T) {
	f := newShelf(t)
	work := f.work("w1")
	if v := f.view(work); v.Kind != kind.Work || v.Entry != nil {
		t.Fatalf("work = %+v", v)
	}
	if err := f.s.ChangeEntry(f.ctx, work, store.EntryChange{Visibility: ptr(store.Public)}); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("a work was logged: %v", err)
	}
	if err := f.s.Place(f.ctx, work, "a", 0); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("a work was placed: %v", err)
	}
	if _, err := f.s.CreateItem(f.ctx, kind.Work, "By Hand", nil); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("a work was made by hand: %v", err)
	}
	if _, err := f.s.CreateItemFromSource(f.ctx, kind.Work, "From A Source", record.SourceBookWork, "w2", reading.BookWork{Title: "From A Source"}); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("a work was made from a source: %v", err)
	}
	if f.view(work).Entry != nil {
		t.Error("the work got an entry")
	}

	if _, err := f.d.Exec(`INSERT INTO entry (item_id, visibility) VALUES (?, 'public')`, work); err != nil {
		t.Fatal(err)
	}
	if public, err := f.s.PublicItems(f.ctx, kind.Work, store.Everything, 10, 0); err != nil || len(public) != 0 {
		t.Errorf("public works = %v, %v", public, err)
	}
	if public, err := f.s.KindsWithSomethingPublic(f.ctx); err != nil || len(public) != 0 {
		t.Errorf("public kinds = %v, %v", public, err)
	}
	if public, err := f.s.PublicItems(f.ctx, "", store.Everything, 10, 0); err != nil || len(public) != 0 {
		t.Errorf("every kind together holds %v, %v", public, err)
	}
	if listed, err := f.s.ListEntries(f.ctx, kind.Work, "", store.EveryEntry); err != nil || len(listed) != 0 {
		t.Errorf("entries of works = %v, %v", listed, err)
	}
}

func TestOnlyABookVersionClaimSetsWhatABookIsAVersionOfContainsOrWasReadIn(t *testing.T) {
	f := newShelf(t)
	firstWork, secondWork, story := f.work("w1"), f.work("w2"), f.work("w3")
	first, second := f.version("k1", "w1"), f.version("k2", "w2")
	f.put(record.SourceBookVersion, "storygraph:k2", reading.BookVersion{Work: "book-work:w2", Contains: []string{"book-work:w3"}, ReadIn: "storygraph:k1"})
	f.rate(first, "a")
	f.rate(second, "a")
	before := f.view(second).Relations

	for _, stands := range []store.Relation{
		{FromID: second, Type: kind.LinkVersionOf, ToID: secondWork},
		{FromID: second, Type: kind.LinkContains, ToID: story},
		{FromID: second, Type: kind.LinkReadIn, ToID: first},
	} {
		if err := f.s.RemoveRelation(f.ctx, stands); !errors.Is(err, store.ErrInvalid) {
			t.Errorf("removing %s: %v", stands.Type, err)
		}
	}
	for _, wanted := range []store.Relation{
		{FromID: second, Type: kind.LinkVersionOf, ToID: firstWork},
		{FromID: first, Type: kind.LinkContains, ToID: story},
		{FromID: first, Type: kind.LinkReadIn, ToID: second},
	} {
		if err := f.s.AddRelation(f.ctx, wanted); !errors.Is(err, store.ErrInvalid) {
			t.Errorf("adding %s: %v", wanted.Type, err)
		}
	}

	if after := f.view(second).Relations; !reflect.DeepEqual(after, before) {
		t.Errorf("relations = %v, want %v", after, before)
	}
	f.wantVersions(firstWork, first)
	f.wantVersions(secondWork, second)
	f.wantPlaces("a", first, second)
}

func TestADismissedMainVersionLeavesTheNextVersionToBeScored(t *testing.T) {
	f := newShelf(t)
	work := f.work("w1")
	main, next, newest := f.version("k1", "w1"), f.version("k2", "w1"), f.version("k3", "w1")
	f.rate(main, "a")
	f.wantWaitingForAScore()

	f.change(main, store.EntryChange{Dismissal: ptr(store.Dismissed)})
	f.wantWaitingForAScore(next)
	f.wantVersions(work, main, next, newest)

	f.change(main, store.EntryChange{Dismissal: ptr(store.Kept)})
	f.wantWaitingForAScore(main)
}

func (f *shelf) knownBooks() []store.KnownBook {
	f.t.Helper()
	known, err := f.s.KnownBooks(f.ctx, record.SourceStoryGraph)
	if err != nil {
		f.t.Fatal(err)
	}
	return known
}

func (f *shelf) wantKnownBooks(want ...store.KnownBook) {
	f.t.Helper()
	if got := f.knownBooks(); !reflect.DeepEqual(got, want) {
		f.t.Errorf("known books\ngot  %+v\nwant %+v", got, want)
	}
}

func storyGraphRow(key string) []record.Identity {
	return []record.Identity{{Source: record.SourceStoryGraph, ExternalID: key}}
}

func TestAKnownBookTellsWhatItsRowSaidAndWhatApChose(t *testing.T) {
	f := newShelf(t)
	work := f.work("w1")
	if err := f.s.ChangeOverride(f.ctx, work, map[string]any{kind.FieldEnglishTitle: "The Plague of Oran"}); err != nil {
		t.Fatal(err)
	}
	book := f.put(record.SourceStoryGraph, "k1", reading.BookSiteRow{Title: "The Plague", ISBN: "9780141185132", Format: reading.FormatPrint, Authors: []string{"Stuart Gilbert", "Albert Camus"}})
	f.put(record.SourceStoryGraphTake, "storygraph:k1", reading.BookSiteTake{Shelf: reading.ShelfRead, DateAdded: "2024-05-01"})
	f.put(record.SourceBookEdition, "storygraph:k1", reading.BookEdition{Title: "Rutto", ISBN: "9789511234562", Format: reading.FormatAudio, ChosenOn: reading.EditionTyped})
	f.put(record.SourceBookCredits, "storygraph:k1", reading.BookCredits{Main: "Albert Camus", With: []string{"A. Friend"}, SettledBy: reading.SettledByAP})
	f.put(record.SourceBookVersion, "storygraph:k1", reading.BookVersion{Work: "book-work:w1"})

	f.wantKnownBooks(store.KnownBook{
		ItemID: book, Key: storyGraphRow("k1")[0], Rows: storyGraphRow("k1"), Dismissal: store.Kept,
		RowISBN: "9780141185132", RowTitle: "The Plague", RowAuthors: []string{"Stuart Gilbert", "Albert Camus"}, RowFormat: reading.FormatPrint,
		ISBN: "9789511234562", Title: "Rutto", Format: reading.FormatAudio,
		Authors: []string{"Albert Camus", "A. Friend"},
		WorkID:  work, DateAdded: "2024-05-01",
	})
}

func TestAGuessedBookIsKnownByItsRowAlone(t *testing.T) {
	f := newShelf(t)
	book := f.put(record.SourceStoryGraph, "k1", reading.BookSiteRow{Title: "Korppi", ISBN: "9789511234562", Authors: []string{"Eero Ahmavaara", "Edgar Allan Poe"}})

	f.wantKnownBooks(store.KnownBook{
		ItemID: book, Key: storyGraphRow("k1")[0], Rows: storyGraphRow("k1"), Dismissal: store.Kept, RowISBN: "9789511234562", RowTitle: "Korppi",
		RowAuthors: []string{"Eero Ahmavaara", "Edgar Allan Poe"}, Title: "Korppi",
	})
}

func TestABookWithoutARowOfTheSiteIsKnownWithoutOne(t *testing.T) {
	f := newShelf(t)
	byHand, err := f.s.CreateItem(f.ctx, kind.Book, "Linna", nil)
	if err != nil {
		t.Fatal(err)
	}
	key, err := store.KeyOf(f.ctx, f.s, byHand)
	if err != nil {
		t.Fatal(err)
	}
	f.put(record.SourceBookCredits, key.String(), reading.BookCredits{Main: "Franz Kafka", SettledBy: reading.SettledByAP})

	f.wantKnownBooks(store.KnownBook{ItemID: byHand, Key: key, Dismissal: store.Kept, Title: "Linna", Authors: []string{"Franz Kafka"}})
}

func TestKnownBooksKeepDismissedOnesAndLeaveOutWorksAndAuthors(t *testing.T) {
	f := newShelf(t)
	f.work("w1")
	f.put(record.SourceAuthorName, "franz kafka", reading.AuthorName{Name: "Franz Kafka"})
	kept, dismissed, unlogged := f.version("k1", "w1"), f.version("k2", "w1"), f.unloggedVersion("k3", "w1")
	f.change(dismissed, store.EntryChange{Dismissal: ptr(store.Dismissed)})

	got := []int64{}
	for _, book := range f.knownBooks() {
		got = append(got, book.ItemID)
		if (book.Dismissal == store.Dismissed) != (book.ItemID == dismissed) {
			t.Errorf("book %d is %s", book.ItemID, book.Dismissal)
		}
	}
	if want := []int64{kept, dismissed, unlogged}; !slices.Equal(got, want) {
		t.Errorf("known books = %v, want %v", got, want)
	}
}

func TestKnownBooksOfAnotherSiteHoldNoRowsOfThisOne(t *testing.T) {
	f := newShelf(t)
	f.put(record.SourceStoryGraph, "k1", reading.BookSiteRow{Title: "Linna"})
	known, err := f.s.KnownBooks(f.ctx, "another-site")
	if err != nil {
		t.Fatal(err)
	}
	if len(known) != 1 || len(known[0].Rows) != 0 || known[0].RowTitle != "" || known[0].Title != "Linna" {
		t.Errorf("known books = %+v", known)
	}
}
