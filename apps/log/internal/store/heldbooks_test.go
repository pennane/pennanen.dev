package store_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

func (f *shelf) hold(rowSource string, rows ...store.HeldRow) {
	f.t.Helper()
	if err := f.s.ReplaceHeldRows(f.ctx, rowSource, rows); err != nil {
		f.t.Fatal(err)
	}
}

func (f *shelf) held() []store.HeldRow {
	f.t.Helper()
	rows, err := f.s.HeldRows(f.ctx)
	if err != nil {
		f.t.Fatal(err)
	}
	return rows
}

func heldRow(title string, reason store.HeldReason, candidates ...int64) store.HeldRow {
	return store.HeldRow{Row: json.RawMessage(`{"title":"` + title + `"}`), Reason: reason, Candidates: candidates}
}

func TestHeldRowsAreReplacedPerSiteAndLeftAloneWhenTheSame(t *testing.T) {
	f := newShelf(t)
	a, b := f.put(record.SourceStoryGraph, "a", reading.BookSiteRow{Title: "A"}), f.put(record.SourceStoryGraph, "b", reading.BookSiteRow{Title: "B"})
	rutto, linna := heldRow("Rutto", store.ProbableSwap, a), heldRow("Linna", store.FitsSeveral, b, a)
	f.hold("one-site", rutto, linna)
	f.hold("another-site", rutto)

	first := f.held()
	if len(first) != 3 || first[0].RowSource != "one-site" || string(first[0].Row) != string(rutto.Row) || first[1].Reason != store.FitsSeveral || !reflect.DeepEqual(first[1].Candidates, []int64{a, b}) {
		t.Fatalf("held rows = %+v", first)
	}
	f.hold("one-site", linna, rutto)
	if again := f.held(); !reflect.DeepEqual(again, first) {
		t.Errorf("the same rows were replaced: %+v, want %+v", again, first)
	}
	for name, changed := range map[string][]store.HeldRow{
		"another candidate": {heldRow("Rutto", store.ProbableSwap, b), linna},
		"another reason":    {heldRow("Rutto", store.FitsSeveral, b), linna},
		"a row less":        {linna},
	} {
		f.hold("one-site", changed...)
		if got := f.held(); len(got) != len(changed)+1 || got[len(got)-1].ID <= first[2].ID {
			t.Errorf("%s: held rows = %+v", name, got)
		}
	}
	f.hold("one-site")
	if left := f.held(); len(left) != 1 || left[0].RowSource != "another-site" {
		t.Errorf("held rows = %+v, want the other site's", left)
	}
}

func heldOn(day string, row store.HeldRow) store.HeldRow {
	row.HeldOn = day
	return row
}

func TestAHeldRowKeepsItsFirstDayWhileItsContentStaysAndOthersChange(t *testing.T) {
	f := newShelf(t)
	a := f.put(record.SourceStoryGraph, "a", reading.BookSiteRow{Title: "A"})
	rutto, linna, pesti := heldRow("Rutto", store.ProbableSwap, a), heldRow("Linna", store.FitsSeveral, a), heldRow("Pesti", store.ProbableSwap, a)
	f.hold("site", heldOn("2026-01-01", rutto), heldOn("2026-01-01", linna))
	f.hold("site", heldOn("2026-02-02", linna), heldOn("2026-02-02", pesti), heldOn("2026-02-02", rutto))
	days := map[string]string{}
	for _, row := range f.held() {
		var held struct{ Title string }
		json.Unmarshal(row.Row, &held)
		days[held.Title] = row.HeldOn
	}
	want := map[string]string{"Rutto": "2026-01-01", "Linna": "2026-01-01", "Pesti": "2026-02-02"}
	if !reflect.DeepEqual(days, want) {
		t.Errorf("days = %v, want %v", days, want)
	}
	f.hold("site", heldOn("2026-03-03", heldRow("Rutto", store.FitsSeveral, a)))
	if got := f.held(); len(got) != 1 || got[0].HeldOn != "2026-03-03" {
		t.Errorf("a changed row: %+v", got)
	}
}

func TestAnUnknownReasonHoldsNothing(t *testing.T) {
	f := newShelf(t)
	f.hold("one-site", heldRow("Rutto", store.ProbableSwap))
	before := f.held()
	if err := f.s.ReplaceHeldRows(f.ctx, "one-site", []store.HeldRow{heldRow("Linna", store.FitsSeveral), heldRow("Rutto", "unsure")}); err == nil {
		t.Error("an unknown reason was held")
	}
	if after := f.held(); !reflect.DeepEqual(after, before) {
		t.Errorf("held rows = %+v, want %+v", after, before)
	}
}

func TestOnlyABookTakesAnEditionAndCredits(t *testing.T) {
	f := newShelf(t)
	game, err := f.s.CreateItem(f.ctx, kind.Game, "Hades", nil)
	if err != nil {
		t.Fatal(err)
	}
	book := f.version("k1", "w1")
	for name, err := range map[string]error{
		"an edition of a game":        f.s.ChooseEdition(f.ctx, game, reading.BookEdition{Title: "Hades"}),
		"credits of a game":           f.s.SetCredits(f.ctx, game, reading.BookCredits{Main: "Someone"}),
		"credits without main author": f.s.SetCredits(f.ctx, book, reading.BookCredits{Main: "!!!"}),
	} {
		if !errors.Is(err, store.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := f.s.ChooseEdition(f.ctx, 999, reading.BookEdition{Title: "Nothing"}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("an edition of nothing: %v", err)
	}
}

func TestCreditsReachEveryVersionAndKeepAnAuthorsSpelling(t *testing.T) {
	f := newShelf(t)
	f.work("w1")
	first, second, apart := f.version("k1", "w1"), f.version("k2", "w1"), f.version("k3", "w2")
	f.put(record.SourceAuthorName, "j r r tolkien", reading.AuthorName{Name: "J. R. R. Tolkien"})
	if err := f.s.SetCredits(f.ctx, second, reading.BookCredits{Main: "J.R.R. Tolkien", With: []string{"Christopher Tolkien", "Priscilla Tolkien"}, SettledBy: reading.SettledByAP}); err != nil {
		t.Fatal(err)
	}
	for _, version := range []int64{first, second} {
		if got := f.view(version).Verdicts.Values["authors"]; !reflect.DeepEqual(got, []string{"J.R.R. Tolkien", "Christopher Tolkien", "Priscilla Tolkien"}) {
			t.Errorf("authors of %d = %v", version, got)
		}
	}
	if got := f.view(apart).Verdicts.Values["authors"]; got != nil {
		t.Errorf("another work's authors = %v", got)
	}
	author, err := f.s.FindByIdentity(f.ctx, record.SourceAuthorName, "j r r tolkien")
	if err != nil {
		t.Fatal(err)
	}
	if name := f.view(author).Verdicts.Values[kind.FieldTitle]; name != "J. R. R. Tolkien" {
		t.Errorf("the author is now written %v", name)
	}
}
