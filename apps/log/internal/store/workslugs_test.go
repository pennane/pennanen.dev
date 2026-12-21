package store_test

import (
	"errors"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

func (f *shelf) wantSlug(itemID int64, want string) {
	f.t.Helper()
	item, err := f.s.GetItem(f.ctx, itemID)
	if err != nil {
		f.t.Fatal(err)
	}
	if item.Slug != want {
		f.t.Errorf("slug = %q, want %q", item.Slug, want)
	}
}

func (f *shelf) titled(workID int64, english string) {
	f.t.Helper()
	if err := f.s.ChangeOverride(f.ctx, workID, map[string]any{kind.FieldEnglishTitle: english}); err != nil {
		f.t.Fatal(err)
	}
}

func (f *shelf) lookedUp(workIDs ...int64) {
	f.t.Helper()
	if err := f.s.WriteBooks(f.ctx, func(w *store.BookWriter) error { return w.TitlesLookedUp(f.ctx, workIDs) }); err != nil {
		f.t.Fatal(err)
	}
}

func TestAPublicWorksAddressMayChangeUntilItsTitlesAreLookedUp(t *testing.T) {
	f := newShelf(t)
	work := f.work("w")
	public := store.Public
	f.change(f.version("a", "w"), store.EntryChange{Visibility: &public})
	f.titled(work, "The Plague")
	if err := f.s.RetitleWorkSlug(f.ctx, work); err != nil {
		t.Fatal(err)
	}
	f.wantSlug(work, "the-plague")
	f.titled(work, "Plague")
	f.lookedUp(work)
	f.wantSlug(work, "plague")
	f.titled(work, "Pest")
	if err := f.s.RetitleWorkSlug(f.ctx, work); err != nil {
		t.Fatal(err)
	}
	f.wantSlug(work, "plague")
}

func TestOnlyAWorkMayNotTakeTheAddressOfTheReadingList(t *testing.T) {
	f := newShelf(t)
	for kindName, want := range map[string]string{kind.Game: "to-read", kind.Author: "to-read"} {
		id, err := f.s.CreateItem(f.ctx, kindName, "To Read", nil)
		if err != nil {
			t.Fatal(err)
		}
		f.wantSlug(id, want)
	}
}

func TestAWorkTakesItsAddressFromItsEnglishTitleElseItsMainVersions(t *testing.T) {
	f := newShelf(t)
	work := f.work("w")
	f.version("a", "w")
	second := f.version("b", "w")

	for _, step := range []struct {
		prepare func()
		want    string
	}{
		{func() {}, "book-a"},
		{func() { f.makeMain(second) }, "book-b"},
		{func() { f.titled(work, "The Plague") }, "the-plague"},
		{func() { f.titled(work, "To Read") }, "to-read-2"},
	} {
		step.prepare()
		if err := f.s.RetitleWorkSlug(f.ctx, work); err != nil {
			t.Fatal(err)
		}
		f.wantSlug(work, step.want)
	}
}

func TestOnlyAWorkIsRetitled(t *testing.T) {
	f := newShelf(t)
	f.work("w")
	if err := f.s.RetitleWorkSlug(f.ctx, f.version("a", "w")); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("err = %v", err)
	}
}

func TestAnAddressIsFixedBeforeAPublicVersionIsHiddenByAnyWay(t *testing.T) {
	private, dismissed, wanted := store.Private, store.Dismissed, kind.Want
	for name, hide := range map[string]func(f *shelf, book int64){
		"visibility": func(f *shelf, book int64) { f.change(book, store.EntryChange{Visibility: &private}) },
		"dismissal":  func(f *shelf, book int64) { f.change(book, store.EntryChange{Dismissal: &dismissed}) },
		"status":     func(f *shelf, book int64) { f.change(book, store.EntryChange{Status: &wanted}) },
	} {
		t.Run(name, func(t *testing.T) {
			f := newShelf(t)
			work := f.work("w")
			book := f.version("a", "w")
			public := store.Public
			f.lookedUp(work)
			f.change(book, store.EntryChange{Visibility: &public})

			hide(f, book)
			f.titled(work, "The Plague")
			if err := f.s.RetitleWorkSlug(f.ctx, work); err != nil {
				t.Fatal(err)
			}
			f.wantSlug(work, "book-a")
		})
	}
}

func TestAnAddressIsFixedBeforeTheBookSettingsHideAVersion(t *testing.T) {
	f := newShelf(t)
	work := f.work("w")
	f.change(f.version("a", "w"), store.EntryChange{Visibility: ptr(store.Auto)})
	f.lookedUp(work)
	book, _ := kind.Get(kind.Book)
	settings, err := f.s.KindSettings(f.ctx, book)
	if err != nil {
		t.Fatal(err)
	}
	for _, shown := range [][]string{{kind.Read}, {}} {
		settings.StatusesShown = shown
		if _, err := f.s.SetKindSettings(f.ctx, book, settings); err != nil {
			t.Fatal(err)
		}
	}
	f.titled(work, "The Plague")
	if err := f.s.RetitleWorkSlug(f.ctx, work); err != nil {
		t.Fatal(err)
	}
	f.wantSlug(work, "book-a")
}

func TestAFixedAddressSurvivesAFoldWhicheverWorkIsLeft(t *testing.T) {
	for _, public := range []string{"a", "b"} {
		t.Run(public, func(t *testing.T) {
			f := newShelf(t)
			works := map[string]int64{"a": f.work("a"), "b": f.work("b longer")}
			books := map[string]int64{"a": f.version("a", "a"), "b": f.version("b", "b longer")}
			f.lookedUp(works["a"], works["b"])
			shown := store.Public
			f.change(books[public], store.EntryChange{Visibility: &shown})
			if err := f.s.FixPublishedWorkSlugs(f.ctx); err != nil {
				t.Fatal(err)
			}
			address := map[string]string{"a": "book-a", "b": "book-b"}[public]
			id := record.Identity{Source: record.SourceWikidata, ExternalID: "Q1"}
			for _, key := range []string{"a", "b"} {
				if err := f.s.WriteBooks(f.ctx, func(w *store.BookWriter) error {
					_, err := w.MatchWhileOpen(f.ctx, works[key], id, reading.WikidataWork{EnglishTitle: "One Work"})
					return err
				}); err != nil {
					t.Fatal(err)
				}
			}
			var left int
			if err := f.d.QueryRow(`SELECT count(*) FROM item WHERE kind = ?`, kind.Work).Scan(&left); err != nil || left != 1 {
				t.Fatalf("%d works left (%v)", left, err)
			}
			var slug string
			if err := f.d.QueryRow(`SELECT slug FROM item WHERE kind = ?`, kind.Work).Scan(&slug); err != nil || slug != address {
				t.Errorf("slug = %q (%v), want %q", slug, err, address)
			}
		})
	}
}

func TestAWorkApSaidNobodyKnowsIsNotMatched(t *testing.T) {
	f := newShelf(t)
	work := f.work("w")
	f.version("a", "w")
	if err := f.s.AnswerNoMatch(f.ctx, work, record.SourceWikidata); err != nil {
		t.Fatal(err)
	}
	if err := f.s.WriteBooks(f.ctx, func(w *store.BookWriter) error {
		result, err := w.MatchWhileOpen(f.ctx, work, record.Identity{Source: record.SourceWikidata, ExternalID: "Q1"}, reading.WikidataWork{EnglishTitle: "One Work"})
		if result.Outcome != store.MatchNotOpen {
			t.Errorf("outcome = %s", result.Outcome)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if claims, err := f.s.RecordedClaims(f.ctx, record.SourceWikidata); err != nil || len(claims) != 0 {
		t.Errorf("claims = %v (%v)", claims, err)
	}
}
