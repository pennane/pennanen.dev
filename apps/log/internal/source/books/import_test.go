package books_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/platform/db"
	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/rule"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/books"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/syncs"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/take"
	"github.com/pennane/pennanen.dev/apps/log/internal/world"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

var bookSite = books.Site{Row: record.SourceStoryGraph, Take: record.SourceStoryGraphTake}

type library struct {
	t     *testing.T
	ctx   context.Context
	d     *sql.DB
	store *store.Store
	day   string
}

func openLibrary(t *testing.T) *library {
	t.Helper()
	return openLibraryProposing(t, books.ShelfProposer, books.AuthorProposer)
}

func openLibraryProposing(t *testing.T, proposers ...rule.Proposer) *library {
	t.Helper()
	ctx := context.Background()
	d, err := db.Open(ctx, filepath.Join(t.TempDir(), "log.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if err := take.WriteKindStatuses(ctx, d, kind.All()); err != nil {
		t.Fatal(err)
	}
	records := record.New(d, reading.ReadRecord, reading.ReadersVersion)
	return &library{t: t, ctx: ctx, d: d, day: "2026-12-01", store: store.New(d, records, world.New(d, records), proposers)}
}

func (l *library) attempt(rows ...books.ShelvedBook) syncs.Report {
	l.t.Helper()
	importer := &books.Importer{Store: l.store, Today: func() string { return l.day }}
	run, err := syncs.New(l.ctx, "book-import-test", books.AuthorProposer.Source, func(ctx context.Context, p *syncs.Progress) error {
		return importer.Import(ctx, p, bookSite, rows)
	}, l.store, nil)
	if err != nil {
		l.t.Fatal(err)
	}
	return run.Run(l.ctx)
}

func (l *library) imports(rows ...books.ShelvedBook) syncs.Report {
	l.t.Helper()
	report := l.attempt(rows...)
	if report.State != syncs.Succeeded {
		l.t.Fatalf("import: %+v", report)
	}
	return report
}

func (l *library) wantCounts(report syncs.Report, want map[string]int) {
	l.t.Helper()
	for _, count := range []string{books.CountSeen, books.CountAdded, books.CountChanged, books.CountUnchanged, books.CountHeld, books.CountMissing, books.CountAuthorsUnclear} {
		if report.Counts[count] != want[count] {
			l.t.Errorf("%s = %d, want %d", count, report.Counts[count], want[count])
		}
	}
}

func (l *library) table(query string, args ...any) []string {
	l.t.Helper()
	rows, err := l.d.Query(query, args...)
	if err != nil {
		l.t.Fatal(err)
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		l.t.Fatal(err)
	}
	found := []string{}
	for rows.Next() {
		cells := make([]sql.NullString, len(columns))
		into := make([]any, len(columns))
		for i := range cells {
			into[i] = &cells[i]
		}
		if err := rows.Scan(into...); err != nil {
			l.t.Fatal(err)
		}
		row := make([]string, len(cells))
		for i, cell := range cells {
			row[i] = cell.String
		}
		found = append(found, strings.Join(row, " | "))
	}
	if err := rows.Err(); err != nil {
		l.t.Fatal(err)
	}
	return found
}

type everythingStored map[string][]string

func (l *library) everythingStored() everythingStored {
	l.t.Helper()
	stored := everythingStored{}
	for name, query := range map[string]string{
		"claims":       `SELECT * FROM record_claim ORDER BY source, external_id`,
		"observations": `SELECT * FROM record_observation ORDER BY id`,
		"items":        `SELECT * FROM item ORDER BY id`,
		"identities":   `SELECT * FROM item_identity ORDER BY id`,
		"verdicts":     `SELECT * FROM item_verdict ORDER BY item_id`,
		"links":        `SELECT * FROM link ORDER BY asserted_source, asserted_external_id, type, to_external_id`,
		"entries":      `SELECT * FROM entry ORDER BY item_id`,
		"statuses":     `SELECT * FROM entry_status ORDER BY item_id`,
		"proposals":    `SELECT * FROM proposal ORDER BY item_id, rule, subject, value`,
		"held rows":    `SELECT * FROM held_book_row ORDER BY id`,
		"candidates":   `SELECT * FROM held_book_row_candidate ORDER BY held_row_id, item_id`,
	} {
		stored[name] = l.table(query)
	}
	return stored
}

func (l *library) wantStored(want everythingStored) {
	l.t.Helper()
	got := l.everythingStored()
	for name := range want {
		if !slices.Equal(got[name], want[name]) {
			l.t.Errorf("%s changed\nfrom %s\nto   %s", name, strings.Join(want[name], "\n     "), strings.Join(got[name], "\n     "))
		}
	}
}

func (l *library) backdateEveryClaim() {
	l.t.Helper()
	if _, err := l.d.Exec(`UPDATE record_claim SET fetched_at = '2020-01-01T00:00:00Z', changed_at = '2020-01-01T00:00:00Z'`); err != nil {
		l.t.Fatal(err)
	}
}

func (l *library) view(itemID int64) store.ItemView {
	l.t.Helper()
	view, err := l.store.GetItem(l.ctx, itemID)
	if err != nil {
		l.t.Fatal(err)
	}
	return view
}

func (l *library) items(kindName string) []store.ItemView {
	l.t.Helper()
	views := []store.ItemView{}
	for _, id := range l.table(`SELECT id FROM item WHERE kind = ? ORDER BY id`, kindName) {
		var itemID int64
		fmt.Sscan(id, &itemID)
		views = append(views, l.view(itemID))
	}
	return views
}

func (l *library) item(kindName, title string) store.ItemView {
	l.t.Helper()
	found := slices.DeleteFunc(l.items(kindName), func(v store.ItemView) bool { return v.Verdicts.Values[kind.FieldTitle] != title })
	if len(found) != 1 {
		l.t.Fatalf("%d %s items are titled %q, want 1", len(found), kindName, title)
	}
	return found[0]
}

func (l *library) book(title string) store.ItemView  { l.t.Helper(); return l.item(kind.Book, title) }
func (l *library) author(name string) store.ItemView { l.t.Helper(); return l.item(kind.Author, name) }

func (l *library) titles(kindName string) []string {
	l.t.Helper()
	titles := []string{}
	for _, view := range l.items(kindName) {
		titles = append(titles, view.Verdicts.Values[kind.FieldTitle].(string))
	}
	slices.Sort(titles)
	return titles
}

func (l *library) change(itemID int64, change store.EntryChange) {
	l.t.Helper()
	if err := l.store.ChangeEntry(l.ctx, itemID, change); err != nil {
		l.t.Fatal(err)
	}
}

func (l *library) chooseStatus(itemID int64, status string) {
	l.t.Helper()
	l.change(itemID, store.EntryChange{Status: &status})
}

func (l *library) dismiss(itemID int64) {
	l.t.Helper()
	dismissed := store.Dismissed
	l.change(itemID, store.EntryChange{Dismissal: &dismissed})
}

func (l *library) chooseEdition(itemID int64, edition reading.BookEdition) {
	l.t.Helper()
	if err := l.store.ChooseEdition(l.ctx, itemID, edition); err != nil {
		l.t.Fatal(err)
	}
}

func (l *library) edition(itemID int64) reading.BookEdition {
	l.t.Helper()
	var edition reading.BookEdition
	stored := l.table(`SELECT data FROM claim WHERE item_id = ? AND source = ?`, itemID, record.SourceBookEdition)
	if len(stored) == 0 {
		return edition
	}
	if err := json.Unmarshal([]byte(stored[0]), &edition); err != nil || len(stored) > 1 {
		l.t.Fatalf("editions of %d: %v (%v)", itemID, stored, err)
	}
	return edition
}

const undated = ""

func (l *library) wantDecided(view store.ItemView, status, decidedBy string) {
	l.t.Helper()
	if view.Entry == nil {
		l.t.Fatalf("%v is not logged", view.Verdicts.Values[kind.FieldTitle])
	}
	if view.Entry.Status != status || view.Entry.StatusDecidedBy != decidedBy {
		l.t.Errorf("%v is %s by %s, want %s by %s", view.Verdicts.Values[kind.FieldTitle], view.Entry.Status, view.Entry.StatusDecidedBy, status, decidedBy)
	}
}

func (l *library) wantStatus(view store.ItemView, status, decidedBy, since string) {
	l.t.Helper()
	l.wantDecided(view, status, decidedBy)
	decidedAt := l.table(`SELECT coalesce(decided_at, '') FROM entry_status WHERE item_id = ?`, view.ID)[0]
	if !strings.HasPrefix(decidedAt, since) || (since == undated && decidedAt != undated) {
		l.t.Errorf("%v is %s since %q, want %q", view.Verdicts.Values[kind.FieldTitle], status, decidedAt, since)
	}
}

func (l *library) heldRows() []store.HeldRow {
	l.t.Helper()
	held, err := l.store.HeldRows(l.ctx)
	if err != nil {
		l.t.Fatal(err)
	}
	return held
}

func on(shelf reading.Shelf, row books.ShelvedBook) books.ShelvedBook {
	row.Shelf = shelf
	return row
}

func lastRead(date string, row books.ShelvedBook) books.ShelvedBook {
	row.LastRead = date
	return row
}

func tomorrow() string { return time.Now().UTC().AddDate(0, 0, 1).Format(time.DateOnly) }

func problemsNaming(report syncs.Report, title string) int {
	named := 0
	for _, problem := range report.Problems {
		if strings.Contains(problem, title) {
			named++
		}
	}
	return named
}

var (
	plagueRow = on(reading.ShelfRead, withISBN(shelved("The Plague", "Albert Camus"), camusISBN))
	ruttoRow  = on(reading.ShelfRead, withISBN(shelved("Rutto", "Albert Camus"), ruttoISBN))
	castleRow = on(reading.ShelfWant, withISBN(shelved("Linna", "Franz Kafka"), kafkaISBN13))
	ravenRow  = on(reading.ShelfRead, shelved("Korppi ja kultakuoriainen", "Eero Ahmavaara", "Edgar Allan Poe"))
)

func TestImportingTwiceChangesNothing(t *testing.T) {
	l := openLibrary(t)
	rating := 4.25
	rated := lastRead("2025-02-02", on(reading.ShelfRead, addedOn(shelved("The Trial", "Franz Kafka"), "2024-07-07")))
	rated.Rating, rated.Review, rated.Translators = &rating, "<div>Loistavia</div>", []string{"Aarno Peromies"}
	withoutADate := on(reading.ShelfReading, addedOn(shelved("Undated", "Someone Else"), ""))
	authorless := shelved("Kalevala")
	l.imports(plagueRow, castleRow, addedOn(shelved("Gone from the file", "Nobody Known"), addedInJune))
	l.day = "2026-12-02"
	file := []books.ShelvedBook{
		ruttoRow, on(reading.ShelfReading, withISBN(shelved("Linna", "Franz Kafka"), "")),
		ravenRow, rated, withoutADate, authorless,
	}
	l.imports(file...)
	if len(l.heldRows()) != 1 {
		t.Fatalf("held rows = %+v, want the swapped one", l.heldRows())
	}
	l.backdateEveryClaim()
	before := l.everythingStored()

	for _, day := range []string{"2026-12-03", "2027-01-01"} {
		l.day = day
		report := l.imports(file...)

		l.wantStored(before)
		l.wantCounts(report, map[string]int{books.CountSeen: 6, books.CountUnchanged: 5, books.CountHeld: 1, books.CountMissing: 2, books.CountAuthorsUnclear: 2})
	}
	slices.Reverse(file)
	l.imports(file...)
	l.wantStored(before)
}

func TestAFirstImportIsDatedByItsReading(t *testing.T) {
	l := openLibrary(t)
	report := l.imports(
		lastRead("2025-02-22", plagueRow),
		castleRow,
		on(reading.ShelfDropped, addedOn(shelved("Undated", "Someone"), "")),
	)

	l.wantStatus(l.book("The Plague"), kind.Read, record.SourceStoryGraph, "2025-02-22T")
	l.wantStatus(l.book("Linna"), kind.Want, record.SourceStoryGraph, addedInMay+"T")
	l.wantStatus(l.book("Undated"), kind.Dropped, record.SourceStoryGraph, undated)
	if by := l.book("Linna").Entry.LoggedBy; by != record.SourceStoryGraph {
		t.Errorf("logged by %q", by)
	}
	l.wantCounts(report, map[string]int{books.CountSeen: 3, books.CountAdded: 3})
}

func TestAMovedShelfIsDatedToday(t *testing.T) {
	l := openLibrary(t)
	l.imports(castleRow)
	l.day = "2026-12-05"
	report := l.imports(on(reading.ShelfReading, castleRow))
	l.wantStatus(l.book("Linna"), kind.Reading, record.SourceStoryGraph, "2026-12-05T")
	l.wantCounts(report, map[string]int{books.CountSeen: 1, books.CountChanged: 1})

	l.day = "2026-12-09"
	rated := on(reading.ShelfReading, castleRow)
	rated.Review = "Still going"
	l.imports(rated)
	l.wantStatus(l.book("Linna"), kind.Reading, record.SourceStoryGraph, "2026-12-05T")
}

func TestApsNewerStatusHoldsAgainstTheSameFile(t *testing.T) {
	l := openLibrary(t)
	l.imports(plagueRow)
	l.chooseStatus(l.book("The Plague").ID, kind.Dropped)
	before := l.everythingStored()

	l.day = tomorrow()
	if report := l.imports(plagueRow); len(report.Problems) != 0 {
		t.Errorf("problems = %v", report.Problems)
	}
	l.wantDecided(l.book("The Plague"), kind.Dropped, record.SourceAP)
	l.wantStored(before)
}

func TestAnAuthorAlreadyFollowsApsStatusWhenTheSameFileComesAgain(t *testing.T) {
	l := openLibrary(t)
	l.imports(castleRow)
	l.chooseStatus(l.book("Linna").ID, kind.Read)
	l.wantDecided(l.author("Franz Kafka"), kind.Read, books.RuleAuthorsBooks)
	before := l.everythingStored()

	l.wantCounts(l.imports(castleRow), map[string]int{books.CountSeen: 1, books.CountUnchanged: 1})
	l.wantStored(before)
}

func TestAShelfThatMeetsApsStatusSaysWhatHappened(t *testing.T) {
	today := time.Now().UTC().Format(time.DateOnly)
	for _, c := range []struct {
		name      string
		apSays    string
		day       string
		moved     books.ShelvedBook
		status    string
		decidedBy string
		told      []string
	}{
		{"a shelf moved after ap's word replaces it", kind.Dropped, tomorrow(), on(reading.ShelfRead, castleRow), kind.Read, record.SourceStoryGraph, []string{"Linna: dropped, chosen in the log, gave way to read from the book site"}},
		{"ap's word later the same day holds", kind.Dropped, today, on(reading.ShelfRead, castleRow), kind.Dropped, record.SourceAP, []string{"Linna: moved to read on the book site, but dropped was chosen in the log after that and stays"}},
		{"a shelf moved to what ap said", kind.Read, tomorrow(), on(reading.ShelfRead, castleRow), kind.Read, record.SourceStoryGraph, nil},
		{"a shelf that says nothing any more", kind.Dropped, tomorrow(), on(reading.ShelfNone, castleRow), kind.Dropped, record.SourceAP, nil},
		{"a shelf that did not move", kind.Dropped, tomorrow(), lastRead("2026-01-01", castleRow), kind.Dropped, record.SourceAP, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := openLibrary(t)
			l.imports(castleRow)
			l.chooseStatus(l.book("Linna").ID, c.apSays)
			l.day = c.day
			report := l.imports(c.moved)

			l.wantDecided(l.book("Linna"), c.status, c.decidedBy)
			if c.told == nil && len(report.Problems) == 0 {
				return
			}
			if c.told == nil || len(report.Problems) != 1 {
				t.Fatalf("problems = %v, want one naming %v", report.Problems, c.told)
			}
			for _, word := range c.told {
				if !strings.Contains(report.Problems[0], word) {
					t.Errorf("%q does not name %q", report.Problems[0], word)
				}
			}
			if again := l.imports(c.moved); len(again.Problems) != 0 {
				t.Errorf("the same file says it again: %v", again.Problems)
			}
		})
	}
}

func TestAStatusOfApsAlreadyReplacedIsNotReportedAgain(t *testing.T) {
	l := openLibrary(t)
	l.imports(castleRow)
	l.chooseStatus(l.book("Linna").ID, kind.Dropped)
	l.day = tomorrow()
	l.imports(on(reading.ShelfReading, castleRow))
	if report := l.imports(on(reading.ShelfRead, castleRow)); len(report.Problems) != 0 {
		t.Errorf("problems = %v", report.Problems)
	}
}

func TestAFirstRowNewerThanApsStatusSaysSo(t *testing.T) {
	l := openLibrary(t)
	id, err := l.store.CreateItem(l.ctx, kind.Book, "Linna", map[string]any{"authors": []any{"Franz Kafka"}})
	if err != nil {
		t.Fatal(err)
	}
	l.chooseStatus(id, kind.Want)
	report := l.imports(lastRead(tomorrow(), on(reading.ShelfRead, castleRow)))
	l.wantDecided(l.view(id), kind.Read, record.SourceStoryGraph)
	if len(report.Problems) != 1 || !strings.Contains(report.Problems[0], "gave way") {
		t.Errorf("problems = %v", report.Problems)
	}
}

func TestADismissedBookAsksNothingOfAp(t *testing.T) {
	l := openLibrary(t)
	l.imports(plagueRow, ravenRow)
	l.dismiss(l.book("The Plague").ID)
	l.dismiss(l.book("Korppi ja kultakuoriainen").ID)
	report := l.imports(ravenRow)
	l.wantCounts(report, map[string]int{books.CountSeen: 1, books.CountUnchanged: 1, books.CountMissing: 1, books.CountAuthorsUnclear: 1})
	if len(report.Problems) != 0 {
		t.Errorf("problems = %v", report.Problems)
	}
}

func TestABlankShelfIsLoggedUntriaged(t *testing.T) {
	l := openLibrary(t)
	l.imports(on(reading.ShelfNone, castleRow))
	l.wantStatus(l.book("Linna"), kind.Untriaged, take.Nobody, undated)
}

func TestAFirstImportOnlyGuessesTheEdition(t *testing.T) {
	l := openLibrary(t)
	l.imports(plagueRow, castleRow, ravenRow)
	if editions := l.table(`SELECT * FROM record_claim WHERE source = ?`, record.SourceBookEdition); len(editions) != 0 {
		t.Errorf("a first import chose %v", editions)
	}
}

func TestAChangedEditionOnTheSiteBecomesChosen(t *testing.T) {
	for _, c := range []struct {
		name    string
		changed books.ShelvedBook
	}{
		{"a new isbn", withISBN(plagueRow, ruttoISBN)},
		{"a new title", withISBN(on(reading.ShelfRead, shelved("The Plague, revised", "Albert Camus")), camusISBN)},
		{"a new format", inFormat(plagueRow, reading.FormatAudio)},
		{"an isbn taken away", withISBN(plagueRow, "")},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := openLibrary(t)
			l.imports(plagueRow)
			before := l.book("The Plague").ID
			c.changed.Translators = []string{"Stuart Gilbert"}
			report := l.imports(c.changed)

			want := reading.BookEdition{Title: c.changed.Title, ISBN: c.changed.ISBN, Format: c.changed.Format, Translators: []string{"Stuart Gilbert"}, ChosenOn: reading.EditionFromBookSite}
			if got := l.edition(before); !reflect.DeepEqual(got, want) {
				t.Errorf("edition = %+v, want %+v", got, want)
			}
			if got := l.book(c.changed.Title).ID; got != before {
				t.Errorf("the changed edition is item %d, want %d", got, before)
			}
			l.wantCounts(report, map[string]int{books.CountSeen: 1, books.CountChanged: 1})
		})
	}
}

func TestAChangeToTheRestOfARowChoosesNoEdition(t *testing.T) {
	l := openLibrary(t)
	l.imports(plagueRow)
	changed := on(reading.ShelfDropped, plagueRow)
	changed.Translators = []string{"Stuart Gilbert"}
	l.imports(changed)
	if got := l.edition(l.book("The Plague").ID); !reflect.DeepEqual(got, reading.BookEdition{}) {
		t.Errorf("edition = %+v", got)
	}
}

var typedRutto = reading.BookEdition{Title: "Rutto", ISBN: ruttoISBN, Format: reading.FormatPrint, Publisher: "Otava", Pages: 300, ChosenOn: reading.EditionTyped}

func TestTheSameOldGuessDoesNotUndoApsEdition(t *testing.T) {
	l := openLibrary(t)
	l.imports(plagueRow)
	book := l.book("The Plague").ID
	l.chooseEdition(book, typedRutto)

	report := l.imports(plagueRow)
	if got := l.edition(book); !reflect.DeepEqual(got, typedRutto) {
		t.Errorf("edition = %+v, want ap's", got)
	}
	l.wantCounts(report, map[string]int{books.CountSeen: 1, books.CountUnchanged: 1})
}

func TestALaterSiteChangeBeatsApsOlderEdition(t *testing.T) {
	l := openLibrary(t)
	l.imports(plagueRow)
	book := l.book("The Plague").ID
	l.chooseEdition(book, typedRutto)

	report := l.imports(withISBN(plagueRow, kafkaISBN13))
	want := reading.BookEdition{Title: "The Plague", ISBN: kafkaISBN13, Format: reading.FormatPrint, ChosenOn: reading.EditionFromBookSite}
	if got := l.edition(book); !reflect.DeepEqual(got, want) {
		t.Errorf("edition = %+v, want %+v", got, want)
	}
	if published := l.view(book).Verdicts.Values["publisher"]; published != nil {
		t.Errorf("ap's publisher %v is left on the site's edition", published)
	}
	if problemsNaming(report, "The Plague") != 1 {
		t.Errorf("nothing said that ap's edition gave way: %v", report.Problems)
	}
	kept := l.table(`SELECT data FROM record_observation WHERE about_source = ? AND signal = ?`, record.SourceBookEdition, record.SignalClaimRemoved)
	if len(kept) != 1 || !strings.Contains(kept[0], "Otava") {
		t.Errorf("ap's edition was not kept as an observation: %v", kept)
	}
}

func TestASiteCatchingUpWithApsEditionChangesNothingOnIt(t *testing.T) {
	l := openLibrary(t)
	l.imports(plagueRow)
	book := l.book("The Plague").ID
	l.chooseEdition(book, typedRutto)

	report := l.imports(ruttoRow)
	if got := l.edition(book); !reflect.DeepEqual(got, typedRutto) {
		t.Errorf("edition = %+v, want ap's with its publisher and pages", got)
	}
	if len(report.Problems) != 0 {
		t.Errorf("problems = %v", report.Problems)
	}
}

func (l *library) moveOnto(itemID int64, row books.ShelvedBook) {
	l.t.Helper()
	importer := &books.Importer{Store: l.store, Today: func() string { return l.day }}
	recorded, err := importer.Recorded(l.ctx, bookSite)
	if err != nil {
		l.t.Fatal(err)
	}
	if err := l.store.WriteBooks(l.ctx, func(w *store.BookWriter) error {
		_, err := recorded.MoveOnto(l.ctx, w, row, itemID)
		return err
	}); err != nil {
		l.t.Fatal(err)
	}
}

func TestApsEditionStaysWhileTheSiteNamesTheSameOne(t *testing.T) {
	romaani := typedRutto
	romaani.Title = "Rutto : romaani"
	hyphenated := typedRutto
	hyphenated.ISBN = "978-951-123-456-2"
	withoutISBN := typedRutto
	withoutISBN.ISBN = ""
	notAnISBN := typedRutto
	notAnISBN.ISBN = "9789511234563"
	bare := withISBN(ruttoRow, "")
	for _, c := range []struct {
		name    string
		chosen  reading.BookEdition
		changed books.ShelvedBook
		kept    bool
	}{
		{"another subtitle, one isbn", romaani, ruttoRow, true},
		{"a hyphenated isbn", hyphenated, ruttoRow, true},
		{"one isbn in another format", typedRutto, inFormat(ruttoRow, reading.FormatEBook), true},
		{"no isbn on ap's, one title", withoutISBN, ruttoRow, true},
		{"no valid isbn on ap's, one title", notAnISBN, ruttoRow, true},
		{"no isbn on the site, title in other letters", typedRutto, withISBN(on(reading.ShelfRead, shelved("RUTTO!", "Albert Camus")), ""), true},
		{"no isbn on the site, format unknown", typedRutto, inFormat(bare, reading.FormatUnknown), true},
		{"two isbns under one title", typedRutto, withISBN(ruttoRow, kafkaISBN13), false},
		{"no isbn on the site, another title", romaani, bare, false},
		{"no isbn on the site, another format", typedRutto, inFormat(bare, reading.FormatAudio), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := openLibrary(t)
			l.imports(plagueRow)
			book := l.book("The Plague").ID
			l.chooseEdition(book, c.chosen)
			l.moveOnto(book, c.changed)
			want := c.chosen
			if !c.kept {
				want = reading.BookEdition{Title: c.changed.Title, ISBN: c.changed.ISBN, Format: c.changed.Format, ChosenOn: reading.EditionFromBookSite}
			}
			if got := l.edition(book); !reflect.DeepEqual(got, want) {
				t.Errorf("edition = %+v, want %+v", got, want)
			}
		})
	}
}

func TestASiteEditionFollowsTheSitesNewTitle(t *testing.T) {
	l := openLibrary(t)
	l.imports(plagueRow)
	l.imports(withISBN(plagueRow, ruttoISBN))
	l.imports(ruttoRow)
	if got := l.edition(l.book("Rutto").ID); got.Title != "Rutto" || got.ISBN != ruttoISBN {
		t.Errorf("edition = %+v", got)
	}
}

func TestAnEditionChangeKeepsStatusScoresAndProse(t *testing.T) {
	l := openLibrary(t)
	l.imports(lastRead("2025-02-22", plagueRow))
	before := l.book("The Plague")
	tier, prose, blurb, hidden := "s", "Rats.", "Plague", store.Private
	l.change(before.ID, store.EntryChange{Scores: map[string]*string{kind.Prestige: &tier}, Prose: &prose, Blurb: &blurb, Visibility: &hidden, AddTags: []string{"another-shot"}})
	before = l.view(before.ID)

	l.imports(lastRead("2025-02-22", withISBN(plagueRow, ruttoISBN)))
	after := l.view(before.ID)
	if !reflect.DeepEqual(after.Entry, before.Entry) {
		t.Errorf("entry = %+v, want %+v", after.Entry, before.Entry)
	}
	if after.Slug != before.Slug || after.Verdicts.Values["isbn"] != ruttoISBN {
		t.Errorf("item = %+v", after)
	}
	l.wantStatus(after, kind.Read, record.SourceStoryGraph, "2025-02-22T")
}

func TestASwappedRowIsHeldAndNotLogged(t *testing.T) {
	l := openLibrary(t)
	l.imports(plagueRow, castleRow)
	plague := l.book("The Plague").ID
	entries := l.table(`SELECT * FROM entry`)

	report := l.imports(ruttoRow, castleRow)
	l.wantCounts(report, map[string]int{books.CountSeen: 2, books.CountUnchanged: 1, books.CountHeld: 1, books.CountMissing: 1})
	if got := l.titles(kind.Book); !slices.Equal(got, []string{"Linna", "The Plague"}) {
		t.Errorf("books = %v", got)
	}
	if got := l.table(`SELECT * FROM entry`); !slices.Equal(got, entries) {
		t.Errorf("entries = %v, want %v", got, entries)
	}
	held := l.heldRows()
	if len(held) != 1 || held[0].Reason != store.ProbableSwap || held[0].RowSource != bookSite.Row || !slices.Equal(held[0].Candidates, []int64{plague}) {
		t.Fatalf("held rows = %+v", held)
	}
	var row books.ShelvedBook
	if err := json.Unmarshal(held[0].Row, &row); err != nil || !reflect.DeepEqual(row, ruttoRow) {
		t.Errorf("held %+v (%v), want %+v", row, err, ruttoRow)
	}

	l.imports(plagueRow, castleRow)
	if held := l.heldRows(); len(held) != 0 {
		t.Errorf("the row is gone from the file but still held: %+v", held)
	}
}

func TestARowThatFitsSeveralBooksIsHeld(t *testing.T) {
	l := openLibrary(t)
	want := []int64{}
	for range 2 {
		id, err := l.store.CreateItem(l.ctx, kind.Book, "Linna", map[string]any{"authors": []any{"Franz Kafka"}})
		if err != nil {
			t.Fatal(err)
		}
		want = append(want, id)
	}
	report := l.imports(castleRow)
	held := l.heldRows()
	if len(held) != 1 || held[0].Reason != store.FitsSeveral || !slices.Equal(held[0].Candidates, want) {
		t.Fatalf("held rows = %+v", held)
	}
	l.wantCounts(report, map[string]int{books.CountSeen: 1, books.CountHeld: 1})
}

func TestAHeldRowCanBeMovedOntoItsBookOrLoggedAsANewOne(t *testing.T) {
	settle := func(l *library, answer func(*books.Recorded, *store.BookWriter, books.ShelvedBook) error) {
		l.t.Helper()
		importer := &books.Importer{Store: l.store, Today: func() string { return l.day }}
		recorded, err := importer.Recorded(l.ctx, bookSite)
		if err != nil {
			l.t.Fatal(err)
		}
		if err := l.store.WriteBooks(l.ctx, func(w *store.BookWriter) error { return answer(recorded, w, ruttoRow) }); err != nil {
			l.t.Fatal(err)
		}
		if err := importer.Propose(l.ctx); err != nil {
			l.t.Fatal(err)
		}
	}
	t.Run("the same entry", func(t *testing.T) {
		l := openLibrary(t)
		l.imports(plagueRow)
		plague := l.book("The Plague").ID
		l.imports(ruttoRow)
		settle(l, func(recorded *books.Recorded, w *store.BookWriter, row books.ShelvedBook) error {
			_, err := recorded.MoveOnto(l.ctx, w, row, plague)
			return err
		})
		if rutto := l.book("Rutto"); rutto.ID != plague || l.edition(plague).ChosenOn != reading.EditionFromBookSite {
			t.Errorf("moved onto %+v", rutto)
		}
		if rows := l.table(`SELECT external_id FROM claim WHERE item_id = ? AND source = ?`, plague, bookSite.Row); len(rows) != 1 {
			t.Errorf("the book holds rows %v, want one", rows)
		}
		l.wantCounts(l.imports(ruttoRow), map[string]int{books.CountSeen: 1, books.CountUnchanged: 1})
		if len(l.heldRows()) != 0 {
			t.Error("the settled row is still held")
		}
	})
	t.Run("another version", func(t *testing.T) {
		l := openLibrary(t)
		l.imports(plagueRow)
		l.imports(ruttoRow)
		settle(l, func(recorded *books.Recorded, w *store.BookWriter, row books.ShelvedBook) error {
			_, err := recorded.LogAsNew(l.ctx, w, row)
			return err
		})
		l.wantStatus(l.book("Rutto"), kind.Read, record.SourceStoryGraph, addedInMay)
		if works := l.items(kind.Work); len(works) != 2 {
			t.Errorf("%d works, want 2", len(works))
		}
		l.wantCounts(l.imports(ruttoRow), map[string]int{books.CountSeen: 1, books.CountUnchanged: 1, books.CountMissing: 1})
	})
	t.Run("an unknown item", func(t *testing.T) {
		l := openLibrary(t)
		l.imports(plagueRow)
		importer := &books.Importer{Store: l.store}
		recorded, err := importer.Recorded(l.ctx, bookSite)
		if err != nil {
			t.Fatal(err)
		}
		err = l.store.WriteBooks(l.ctx, func(w *store.BookWriter) error {
			_, err := recorded.MoveOnto(l.ctx, w, ruttoRow, 999)
			return err
		})
		if !errors.Is(err, store.ErrNotFound) {
			t.Errorf("moving onto no book: %v", err)
		}
	})
}

func TestAMissingBookIsReportedAndKept(t *testing.T) {
	l := openLibrary(t)
	l.imports(plagueRow, castleRow)
	before := l.everythingStored()

	report := l.imports(castleRow)
	l.wantStored(before)
	l.wantCounts(report, map[string]int{books.CountSeen: 1, books.CountUnchanged: 1, books.CountMissing: 1})
	if problemsNaming(report, "The Plague") != 1 || len(report.Problems) != 1 {
		t.Errorf("problems = %v", report.Problems)
	}
}

func TestAnEmptyFileFailsAndChangesNothing(t *testing.T) {
	l := openLibrary(t)
	l.imports(plagueRow)
	l.imports(ruttoRow)
	before := l.everythingStored()
	if len(before["held rows"]) != 1 {
		t.Fatalf("held rows = %v", before["held rows"])
	}

	report := l.attempt()
	if report.State != syncs.Failed || !slices.Contains(report.Problems, books.ErrNoRows.Error()) {
		t.Errorf("an empty file: %+v", report)
	}
	l.wantStored(before)
}

func TestAnImportThatStopsHalfwayLeavesNothingBehind(t *testing.T) {
	l := openLibrary(t)
	l.imports(plagueRow)
	before := l.everythingStored()
	if _, err := l.d.Exec(`CREATE TRIGGER stops BEFORE INSERT ON record_claim WHEN NEW.source = 'book-credits' BEGIN SELECT RAISE(ABORT, 'the disk is full'); END`); err != nil {
		t.Fatal(err)
	}
	file := []books.ShelvedBook{withISBN(plagueRow, ruttoISBN), castleRow}
	report := l.attempt(file...)
	if report.State != syncs.Failed || report.Counts[books.CountAdded] != 0 {
		t.Errorf("an import that stopped: %+v", report)
	}
	l.wantStored(before)

	if _, err := l.d.Exec(`DROP TRIGGER stops`); err != nil {
		t.Fatal(err)
	}
	l.wantCounts(l.imports(file...), map[string]int{books.CountSeen: 2, books.CountAdded: 1, books.CountChanged: 1})
}

func TestASecondRunLogsWhatAFailedRulePassLeft(t *testing.T) {
	broken := books.ShelfProposer
	passes := 0
	broken.Propose = func(ctx context.Context, q record.Queryer) ([]rule.Proposal, error) {
		if passes++; passes == 1 {
			return nil, errors.New("the rules stopped")
		}
		return books.ShelfProposer.Propose(ctx, q)
	}
	l := openLibraryProposing(t, broken, books.AuthorProposer)
	if report := l.attempt(plagueRow, castleRow); report.State != syncs.Failed {
		t.Fatalf("a failed rule pass: %+v", report)
	}
	if entries := l.table(`SELECT * FROM entry`); len(entries) != 0 {
		t.Fatalf("entries = %v", entries)
	}

	l.wantCounts(l.imports(plagueRow, castleRow), map[string]int{books.CountSeen: 2, books.CountUnchanged: 2})
	l.wantStatus(l.book("The Plague"), kind.Read, record.SourceStoryGraph, addedInMay)
	l.wantStatus(l.author("Franz Kafka"), kind.Want, books.RuleAuthorsBooks, addedInMay)
	if works := l.items(kind.Work); len(works) != 2 {
		t.Errorf("%d works, want 2", len(works))
	}
}

func TestEveryNewBookGetsItsOwnWork(t *testing.T) {
	l := openLibrary(t)
	l.imports(plagueRow, castleRow)
	works := map[int64]string{}
	for _, title := range []string{"The Plague", "Linna"} {
		view := l.book(title)
		for _, relation := range view.Relations {
			if relation.Type == kind.LinkVersionOf && relation.FromID == view.ID {
				works[relation.ToID] = title
				if work := l.view(relation.ToID); work.Kind != kind.Work || work.Entry != nil || work.Verdicts.Values[kind.FieldTitle] != title {
					t.Errorf("work of %s = %+v", title, work)
				}
			}
		}
	}
	if len(works) != 2 || len(l.items(kind.Work)) != 2 {
		t.Errorf("works = %v of %d", works, len(l.items(kind.Work)))
	}
}

func TestASecondVersionInTheFileIsItsOwnEntry(t *testing.T) {
	l := openLibrary(t)
	english := on(reading.ShelfRead, shelved("The Metamorphosis", "Franz Kafka"))
	finnish := on(reading.ShelfRead, shelved("Muodonmuutos", "Franz Kafka"))
	l.imports(english)
	for range 2 {
		l.imports(english, finnish)
	}
	l.wantStatus(l.book("The Metamorphosis"), kind.Read, record.SourceStoryGraph, addedInMay)
	l.wantStatus(l.book("Muodonmuutos"), kind.Read, record.SourceStoryGraph, addedInMay)
	if len(l.heldRows()) != 0 || len(l.items(kind.Book)) != 2 {
		t.Errorf("held %v, books %v", l.heldRows(), l.titles(kind.Book))
	}
}

func TestOneAuthorIsSettledAndSeveralAreNot(t *testing.T) {
	l := openLibrary(t)
	report := l.imports(plagueRow, ravenRow)
	if got := l.titles(kind.Author); !slices.Equal(got, []string{"Albert Camus"}) {
		t.Errorf("authors = %v", got)
	}
	if got := l.book("The Plague").Verdicts.Values["authors"]; !reflect.DeepEqual(got, []string{"Albert Camus"}) {
		t.Errorf("authors of The Plague = %v", got)
	}
	if got := l.book("Korppi ja kultakuoriainen").Verdicts.Values["authors"]; got != nil {
		t.Errorf("authors of Korppi ja kultakuoriainen = %v", got)
	}
	l.wantCounts(report, map[string]int{books.CountSeen: 2, books.CountAdded: 2, books.CountAuthorsUnclear: 1})
	if problemsNaming(report, "Korppi ja kultakuoriainen") != 1 || len(report.Problems) != 1 {
		t.Errorf("problems = %v", report.Problems)
	}
}

func (l *library) nameAuthor(itemID int64, credits reading.BookCredits) {
	l.t.Helper()
	if err := l.store.SetCredits(l.ctx, itemID, credits); err != nil {
		l.t.Fatal(err)
	}
}

func TestAnAuthorApNamedSurvivesTheNextImport(t *testing.T) {
	for _, settledBy := range []reading.SettledBy{reading.SettledByAP, reading.SettledByCatalogue} {
		l := openLibrary(t)
		l.imports(ravenRow)
		raven := l.book("Korppi ja kultakuoriainen").ID
		l.nameAuthor(raven, reading.BookCredits{Main: "Edgar Allan Poe", SettledBy: settledBy})

		fewer, translated := ravenRow, ravenRow
		fewer.Authors = []string{"Eero Ahmavaara"}
		translated.Authors = []string{"E. A. Poe", "Eero Ahmavaara"}
		for _, row := range []books.ShelvedBook{ravenRow, fewer, translated} {
			row.ISBN = ruttoISBN
			report := l.imports(row)
			if got := l.view(raven).Verdicts.Values["authors"]; !reflect.DeepEqual(got, []string{"Edgar Allan Poe"}) {
				t.Errorf("settled by %s, then a row by %v: authors = %v", settledBy, row.Authors, got)
			}
			l.wantCounts(report, map[string]int{books.CountSeen: 1, books.CountChanged: 1})
		}
		l.wantStatus(l.author("Edgar Allan Poe"), kind.Read, books.RuleAuthorsBooks, addedInMay)
	}
}

func TestAnAuthorTheImportSettledFollowsTheRow(t *testing.T) {
	l := openLibrary(t)
	l.imports(plagueRow)
	renamed := plagueRow
	renamed.Authors = []string{"A. Camus"}
	l.imports(renamed)
	if got := l.book("The Plague").Verdicts.Values["authors"]; !reflect.DeepEqual(got, []string{"A. Camus"}) {
		t.Errorf("authors = %v", got)
	}

	several := plagueRow
	several.Authors = []string{"Stuart Gilbert", "A. Camus"}
	for range 2 {
		l.wantCounts(countsButChange(l.imports(several)), map[string]int{books.CountSeen: 1, books.CountAuthorsUnclear: 1})
	}
	if got := l.titles(kind.Author); !slices.Equal(got, []string{"A. Camus", "Albert Camus"}) {
		t.Errorf("authors = %v, want none of the unclear ones", got)
	}
}

func countsButChange(report syncs.Report) syncs.Report {
	delete(report.Counts, books.CountChanged)
	delete(report.Counts, books.CountUnchanged)
	return report
}

func TestVersionsOfAWorkWithDifferentSpellingsSettleOnce(t *testing.T) {
	l := openLibrary(t)
	english, finnish := shelved("Notes", "Fyodor Dostoevsky"), shelved("Kellariloukko", "Fjodor Dostojevski")
	l.imports(english, finnish)
	work := l.table(`SELECT external_id FROM claim WHERE source = ? AND item_id = (SELECT to_id FROM relation WHERE type = ? AND from_id = ?)`, record.SourceBookWork, kind.LinkVersionOf, l.book("Notes").ID)[0]
	key := l.table(`SELECT external_id FROM claim WHERE source = ? AND item_id = ?`, bookSite.Row, l.book("Kellariloukko").ID)[0]
	if err := l.store.PutClaim(l.ctx, record.Identity{Source: record.SourceBookVersion, ExternalID: bookSite.Row + ":" + key}, reading.BookVersion{Work: record.SourceBookWork + ":" + work}); err != nil {
		t.Fatal(err)
	}
	l.nameAuthor(l.book("Notes").ID, reading.BookCredits{Main: "Fyodor Dostoevsky", SettledBy: reading.SettledByImport})
	if got := l.book("Kellariloukko").Verdicts.Values["authors"]; !reflect.DeepEqual(got, []string{"Fyodor Dostoevsky"}) {
		t.Fatalf("the other version's authors = %v", got)
	}
	l.imports(english, finnish)
	before := l.everythingStored()
	l.imports(english, finnish)
	l.wantStored(before)
}

func TestABookAddedByHandIsNotDuplicated(t *testing.T) {
	l := openLibrary(t)
	id, err := l.store.CreateItem(l.ctx, kind.Book, "Linna", map[string]any{"authors": []any{"Franz Kafka"}})
	if err != nil {
		t.Fatal(err)
	}
	l.chooseStatus(id, kind.Reading)

	for n, want := range []string{books.CountChanged, books.CountUnchanged} {
		l.wantCounts(l.imports(castleRow), map[string]int{books.CountSeen: 1, want: 1})
		if linna := l.book("Linna"); linna.ID != id || linna.Entry.Status != kind.Reading || len(linna.Takes) != 1 {
			t.Errorf("import %d: %+v", n+1, linna)
		}
	}
	if got := l.edition(id); !reflect.DeepEqual(got, reading.BookEdition{}) {
		t.Errorf("a first import chose %+v", got)
	}
	if len(l.items(kind.Work)) != 1 {
		t.Errorf("%d works, want 1", len(l.items(kind.Work)))
	}
}

func TestADismissedBookStaysDismissedWhileItsRowIsKept(t *testing.T) {
	l := openLibrary(t)
	l.imports(plagueRow)
	plague := l.book("The Plague").ID
	l.dismiss(plague)

	l.day = tomorrow()
	l.imports(on(reading.ShelfReading, withISBN(plagueRow, ruttoISBN)))
	view := l.view(plague)
	if view.DismissedAt == "" || len(l.items(kind.Book)) != 1 {
		t.Errorf("a dismissed book came back: %+v", view)
	}
	if view.Verdicts.Values["isbn"] != ruttoISBN || view.Takes[0].Values["shelf"] != string(reading.ShelfReading) {
		t.Errorf("its row and take were not kept: %+v", view)
	}
}
