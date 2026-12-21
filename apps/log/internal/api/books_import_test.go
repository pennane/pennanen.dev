package api_test

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/syncs"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

const (
	storyGraphHeader = "Title,Authors,Contributors,ISBN/UID,Format,Read Status,Date Added,Last Date Read,Star Rating,Review\n"
	camusISBN        = "9780141185132"
	ruttoISBN        = "9789511234562"
	kafkaISBN        = "9789510427484"
)

func storyGraphRow(title, authors, isbn, status string) string {
	return fmt.Sprintf("%q,%q,\"\",%q,\"paperback\",%q,\"2024/05/01\",\"\",\"\",\"\"\n", title, authors, isbn, status)
}

func storyGraphFile(rows ...string) string {
	return storyGraphHeader + strings.Join(rows, "")
}

var (
	plagueFile = storyGraphFile(storyGraphRow("The Plague", "Albert Camus", camusISBN, "read"), storyGraphRow("Linna", "Franz Kafka", kafkaISBN, "to-read"))
	ruttoFile  = storyGraphFile(storyGraphRow("Rutto", "Albert Camus", ruttoISBN, "read"), storyGraphRow("Linna", "Franz Kafka", kafkaISBN, "to-read"))
)

func (b *booksServer) get(path string) string {
	b.t.Helper()
	code, body := call(b.t, b.srv, "GET", path, token, "")
	if code != http.StatusOK {
		b.t.Fatalf("GET %s: %d %s", path, code, body)
	}
	return body
}

func (b *booksServer) importFile(file string) syncs.Report {
	b.t.Helper()
	code, body := call(b.t, b.srv, "POST", "/admin/books/import/storygraph", token, file)
	if code != http.StatusOK {
		b.t.Fatalf("import: %d %s", code, body)
	}
	var report syncs.Report
	if err := json.Unmarshal([]byte(body), &report); err != nil {
		b.t.Fatal(err)
	}
	return report
}

type heldCandidate struct {
	ItemID int64  `json:"itemId"`
	Title  string `json:"title"`
	Row    *struct {
		Title   string   `json:"title"`
		ISBN    string   `json:"isbn"`
		Format  string   `json:"format"`
		Authors []string `json:"authors"`
	} `json:"row"`
	Status    string `json:"status"`
	Dismissal string `json:"dismissal"`
	Shown     struct {
		Title   string   `json:"title"`
		ISBN    string   `json:"isbn"`
		Format  string   `json:"format"`
		Authors []string `json:"authors"`
	} `json:"shown"`
}

type heldView struct {
	ID         int64           `json:"id"`
	Reason     string          `json:"reason"`
	Title      string          `json:"title"`
	Authors    []string        `json:"authors"`
	ISBN       string          `json:"isbn"`
	Format     string          `json:"format"`
	Shelf      string          `json:"shelf"`
	Candidates []heldCandidate `json:"candidates"`
}

func (b *booksServer) held() []heldView {
	b.t.Helper()
	var held []heldView
	if err := json.Unmarshal([]byte(b.get("/admin/books/held")), &held); err != nil {
		b.t.Fatal(err)
	}
	return held
}

func (b *booksServer) idOf(title string) int64 {
	b.t.Helper()
	var id int64
	slug := strings.ReplaceAll(strings.ToLower(title), " ", "-")
	if err := b.d.QueryRow(`SELECT id FROM item WHERE kind = ? AND slug = ?`, kind.Book, slug).Scan(&id); err != nil {
		b.t.Fatalf("book %q: %v", title, err)
	}
	return id
}

func (b *booksServer) stored() map[string][]string {
	b.t.Helper()
	stored := map[string][]string{}
	for name, query := range map[string]string{
		"claims":     `SELECT * FROM record_claim ORDER BY source, external_id`,
		"items":      `SELECT * FROM item ORDER BY id`,
		"identities": `SELECT * FROM item_identity ORDER BY id`,
		"links":      `SELECT * FROM link ORDER BY asserted_source, asserted_external_id, type, to_external_id`,
		"statuses":   `SELECT * FROM entry_status ORDER BY item_id`,
		"held":       `SELECT * FROM held_book_row ORDER BY id`,
		"candidates": `SELECT * FROM held_book_row_candidate ORDER BY held_row_id, item_id`,
	} {
		stored[name] = tableOf(b.t, b.d, query)
	}
	return stored
}

func tableOf(t *testing.T, d *sql.DB, query string) []string {
	t.Helper()
	rows, err := d.Query(query)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	columns, _ := rows.Columns()
	found := []string{}
	for rows.Next() {
		cells := make([]sql.NullString, len(columns))
		into := make([]any, len(columns))
		for i := range cells {
			into[i] = &cells[i]
		}
		if err := rows.Scan(into...); err != nil {
			t.Fatal(err)
		}
		row := make([]string, len(cells))
		for i, cell := range cells {
			row[i] = cell.String
		}
		found = append(found, strings.Join(row, " | "))
	}
	return found
}

func (b *booksServer) wantUnchangedBy(what string, act func()) {
	b.t.Helper()
	before := b.stored()
	act()
	after := b.stored()
	for name := range before {
		if !slices.Equal(before[name], after[name]) {
			b.t.Errorf("%s changed %s\nfrom %s\nto   %s", what, name, strings.Join(before[name], "\n     "), strings.Join(after[name], "\n     "))
		}
	}
}

func (b *booksServer) backdate() {
	b.t.Helper()
	if _, err := b.d.Exec(`UPDATE record_claim SET fetched_at = '2020-01-01T00:00:00Z', changed_at = '2020-01-01T00:00:00Z'`); err != nil {
		b.t.Fatal(err)
	}
}

func (b *booksServer) swapped() (plague int64, held heldView) {
	b.t.Helper()
	b.importFile(plagueFile)
	plague = b.idOf("The Plague")
	b.importFile(ruttoFile)
	rows := b.held()
	if len(rows) != 1 {
		b.t.Fatalf("held = %+v", rows)
	}
	return plague, rows[0]
}

func (b *booksServer) answer(id int64, body string) (int, string) {
	return call(b.t, b.srv, "POST", fmt.Sprintf("/admin/books/held/%d", id), token, body)
}

func TestEveryBookRouteNeedsTheAdminToken(t *testing.T) {
	b := newBooksServer(t)
	for _, route := range []struct{ method, path string }{
		{"POST", "/admin/books/import/storygraph"},
		{"GET", "/admin/books/held"},
		{"POST", "/admin/books/held/1"},
		{"GET", "/admin/books/unclear-authors"},
		{"PUT", "/admin/books/1/credits"},
	} {
		for _, auth := range []string{"", "wrong"} {
			if code, body := call(t, b.srv, route.method, route.path, auth, `{}`); code != http.StatusUnauthorized {
				t.Errorf("%s %s with %q: %d %s", route.method, route.path, auth, code, body)
			}
		}
	}
}

func TestAnImportReportsAndLogsTheBooks(t *testing.T) {
	b := newBooksServer(t)
	report := b.importFile(plagueFile)
	if report.State != syncs.Succeeded || report.Counts["books-seen"] != 2 || report.Counts["books-added"] != 2 {
		t.Errorf("report = %+v", report)
	}
	b.wantStatus("the-plague", kind.Read)
	b.wantStatus("linna", kind.Want)
	b.wantStatus("albert-camus", kind.Read)
	again := b.importFile(plagueFile)
	if again.Counts["books-unchanged"] != 2 || again.Counts["books-added"] != 0 {
		t.Errorf("the same file again: %+v", again)
	}
}

func TestAnUnknownSiteIsNotFoundAndAReaderRefusesWhatItCannotRead(t *testing.T) {
	b := newBooksServer(t)
	b.importFile(plagueFile)
	b.wantUnchangedBy("a refused upload", func() {
		if code, body := call(t, b.srv, "POST", "/admin/books/import/goodreads", token, plagueFile); code != http.StatusNotFound {
			t.Errorf("unknown site: %d %s", code, body)
		}
		for name, file := range map[string]string{
			"no columns": "Title,Pages\nA,1\n",
			"no books":   storyGraphHeader,
			"empty":      "",
			"a bad row":  storyGraphFile(storyGraphRow("X", "Y", "", "invented")),
		} {
			code, body := call(t, b.srv, "POST", "/admin/books/import/storygraph", token, file)
			var failure struct {
				Error string `json:"error"`
			}
			if code != http.StatusBadRequest || json.Unmarshal([]byte(body), &failure) != nil || failure.Error == "" {
				t.Errorf("%s: %d %s", name, code, body)
			}
		}
	})
	if !strings.Contains(refusalTo(t, b, "Title,Pages\nA,1\n"), "StoryGraph") {
		t.Error("the reader's own message is not shown")
	}
}

func refusalTo(t *testing.T, b *booksServer, file string) string {
	t.Helper()
	_, body := call(t, b.srv, "POST", "/admin/books/import/storygraph", token, file)
	return body
}

func TestAFileOverEightMegabytesIsRefusedNotCutShort(t *testing.T) {
	b := newBooksServer(t)
	b.importFile(plagueFile)
	huge := plagueFile + strings.Repeat(storyGraphRow("Filler", "Nobody", "", "read"), 8<<20/len(storyGraphRow("Filler", "Nobody", "", "read"))+1)
	b.wantUnchangedBy("a file over the limit", func() {
		if code, body := call(t, b.srv, "POST", "/admin/books/import/storygraph", token, huge); code != http.StatusRequestEntityTooLarge {
			t.Errorf("huge file: %d %.100s", code, body)
		}
	})
}

func TestAFailedImportLeavesHeldRowsAsTheyWere(t *testing.T) {
	b := newBooksServer(t)
	b.swapped()
	b.wantUnchangedBy("a failed import", func() {
		call(t, b.srv, "POST", "/admin/books/import/storygraph", token, "Title,Pages\nA,1\n")
		call(t, b.srv, "POST", "/admin/books/import/storygraph", token, storyGraphHeader)
	})
	if len(b.held()) != 1 {
		t.Error("the held row is gone")
	}
}

func TestHeldRowsShowOldAndNewSideBySide(t *testing.T) {
	b := newBooksServer(t)
	plague, held := b.swapped()
	if held.Reason != "probable-swap" || held.Title != "Rutto" || held.ISBN != ruttoISBN || held.Format != "print" || held.Shelf != "read" || !slices.Equal(held.Authors, []string{"Albert Camus"}) {
		t.Errorf("held = %+v", held)
	}
	if len(held.Candidates) != 1 {
		t.Fatalf("candidates = %+v", held.Candidates)
	}
	candidate := held.Candidates[0]
	if candidate.ItemID != plague || candidate.Title != "The Plague" || candidate.Row == nil || candidate.Row.Title != "The Plague" || candidate.Row.ISBN != camusISBN || candidate.Shown.Title != "The Plague" || !slices.Equal(candidate.Shown.Authors, []string{"Albert Camus"}) {
		t.Errorf("candidate = %+v", candidate)
	}
	raw := b.get("/admin/books/held")
	for _, leaked := range []string{"claim", "external", "storygraph:"} {
		if strings.Contains(raw, leaked) {
			t.Errorf("held rows show %q: %s", leaked, raw)
		}
	}
	if got := strings.TrimSpace(newBooksServer(t).get("/admin/books/held")); got != "[]" {
		t.Errorf("no held rows = %s", got)
	}
}

func TestTheSameEntryMovesTheRowAndKeepsWhatApSaid(t *testing.T) {
	b := newBooksServer(t)
	plague, held := b.swapped()
	b.send("PATCH", fmt.Sprintf("/admin/items/%d/entry", plague), `{"status":"reading","prose":"Rats."}`)

	code, body := b.answer(held.ID, fmt.Sprintf(`{"decision":"same-entry","itemId":%d}`, plague))
	if code != http.StatusOK {
		t.Fatalf("answer: %d %s", code, body)
	}
	var status, prose, chosenOn string
	err := b.d.QueryRow(`
		SELECT st.status, coalesce(e.prose, ''), coalesce(json_extract(c.data, '$.chosenOn'), '')
		FROM item i JOIN entry_status st ON st.item_id = i.id JOIN entry e ON e.item_id = i.id
		LEFT JOIN record_claim c ON c.source = 'book-edition'
		WHERE i.id = ?`, plague).Scan(&status, &prose, &chosenOn)
	view, viewErr := b.st.GetItem(t.Context(), plague)
	if err != nil || viewErr != nil || view.Verdicts.Values["title"] != "Rutto" || status != kind.Reading || prose != "Rats." || chosenOn != "book-site" {
		t.Errorf("book = %v %q %q %q (%v)", view.Verdicts.Values["title"], status, prose, chosenOn, err)
	}
	var books int
	b.d.QueryRow(`SELECT count(*) FROM item WHERE kind = ?`, kind.Book).Scan(&books)
	if books != 2 {
		t.Errorf("%d books, want 2", books)
	}
}

func TestAnotherVersionIsLoggedAsANewEntryWithItsOwnWork(t *testing.T) {
	b := newBooksServer(t)
	plague, held := b.swapped()
	if code, body := b.answer(held.ID, `{"decision":"another-version"}`); code != http.StatusOK {
		t.Fatalf("answer: %d %s", code, body)
	}
	rutto := b.idOf("Rutto")
	if rutto == plague || b.idOf("The Plague") != plague {
		t.Error("the new version took the old entry")
	}
	b.wantStatus("rutto", kind.Read)
	var works int
	b.d.QueryRow(`SELECT count(*) FROM item WHERE kind = ?`, kind.Work).Scan(&works)
	if works != 3 {
		t.Errorf("%d works, want 3 (Linna, The Plague, Rutto)", works)
	}
	if len(b.held()) != 0 {
		t.Error("the answered row is still held")
	}
}

func TestTheSameFileAgainAfterAnAnswerHoldsNothingAndChangesNothing(t *testing.T) {
	for name, decision := range map[string]func(plague int64) string{
		"same-entry":      func(plague int64) string { return fmt.Sprintf(`{"decision":"same-entry","itemId":%d}`, plague) },
		"another-version": func(int64) string { return `{"decision":"another-version"}` },
	} {
		t.Run(name, func(t *testing.T) {
			b := newBooksServer(t)
			plague, held := b.swapped()
			if code, body := b.answer(held.ID, decision(plague)); code != http.StatusOK {
				t.Fatalf("answer: %d %s", code, body)
			}
			b.backdate()
			b.wantUnchangedBy("the same file again", func() { b.importFile(ruttoFile) })
			if len(b.held()) != 0 {
				t.Errorf("held again: %+v", b.held())
			}
		})
	}
}

func TestADecisionNeedsAHeldRowAndAFittingBody(t *testing.T) {
	b := newBooksServer(t)
	plague, held := b.swapped()
	linna := b.idOf("Linna")
	b.wantUnchangedBy("a refused answer", func() {
		for name, c := range map[string]struct {
			id   int64
			body string
			want int
		}{
			"an item that is not a candidate": {held.ID, fmt.Sprintf(`{"decision":"same-entry","itemId":%d}`, linna), http.StatusUnprocessableEntity},
			"an item that does not exist":     {held.ID, `{"decision":"same-entry","itemId":9999}`, http.StatusUnprocessableEntity},
			"same-entry without an item":      {held.ID, `{"decision":"same-entry"}`, http.StatusUnprocessableEntity},
			"another-version with an item":    {held.ID, fmt.Sprintf(`{"decision":"another-version","itemId":%d}`, plague), http.StatusUnprocessableEntity},
			"another-version with item zero":  {held.ID, `{"decision":"another-version","itemId":0}`, http.StatusUnprocessableEntity},
			"an unknown decision":             {held.ID, `{"decision":"maybe"}`, http.StatusUnprocessableEntity},
			"no decision":                     {held.ID, `{}`, http.StatusUnprocessableEntity},
			"a row that is not held":          {held.ID + 50, `{"decision":"another-version"}`, http.StatusNotFound},
			"a body that is not json":         {held.ID, `decision`, http.StatusBadRequest},
			"a field nobody knows":            {held.ID, `{"decision":"another-version","reason":"x"}`, http.StatusBadRequest},
			"an id that is not a number":      {0, `{"decision":"another-version"}`, http.StatusBadRequest},
		} {
			path := fmt.Sprintf("/admin/books/held/%d", c.id)
			if c.id == 0 {
				path = "/admin/books/held/abc"
			}
			if code, body := call(t, b.srv, "POST", path, token, c.body); code != c.want {
				t.Errorf("%s: %d %s, want %d", name, code, body, c.want)
			}
		}
	})
}

func TestARowIsDecidedOnce(t *testing.T) {
	b := newBooksServer(t)
	plague, held := b.swapped()
	body := fmt.Sprintf(`{"decision":"same-entry","itemId":%d}`, plague)
	if code, answer := b.answer(held.ID, body); code != http.StatusOK {
		t.Fatalf("first answer: %d %s", code, answer)
	}
	b.wantUnchangedBy("the second answer", func() {
		if code, answer := b.answer(held.ID, body); code != http.StatusNotFound {
			t.Errorf("second answer: %d %s", code, answer)
		}
		if code, answer := b.answer(held.ID, `{"decision":"another-version"}`); code != http.StatusNotFound {
			t.Errorf("second answer, other decision: %d %s", code, answer)
		}
	})
}

func TestAnAnswerRunsTheRules(t *testing.T) {
	b := newBooksServer(t)
	_, held := b.swapped()
	b.shelves.run, b.authors.run = 0, 0
	if code, body := b.answer(held.ID, `{"decision":"another-version"}`); code != http.StatusOK {
		t.Fatalf("answer: %d %s", code, body)
	}
	if b.shelves.run == 0 || b.authors.run == 0 {
		t.Errorf("rules run: shelves %d, authors %d", b.shelves.run, b.authors.run)
	}
}

func TestAnAnswerAndAnImportNeverOverlap(t *testing.T) {
	b := newBooksServer(t)
	_, held := b.swapped()
	var wait sync.WaitGroup
	wait.Add(3)
	go func() { defer wait.Done(); b.answer(held.ID, `{"decision":"another-version"}`) }()
	go func() { defer wait.Done(); call(t, b.srv, "POST", "/admin/books/import/storygraph", token, ruttoFile) }()
	go func() { defer wait.Done(); call(t, b.srv, "POST", "/admin/books/import/storygraph", token, ruttoFile) }()
	wait.Wait()
	var ruttos int
	b.d.QueryRow(`SELECT count(*) FROM item WHERE kind = ? AND slug LIKE 'rutto%'`, kind.Book).Scan(&ruttos)
	if ruttos != 1 {
		t.Errorf("%d books titled Rutto, want 1", ruttos)
	}
	if left := b.held(); len(left) != 0 {
		t.Errorf("answered row held again: %+v", left)
	}
}

type unclearBook struct {
	ItemID int64    `json:"itemId"`
	Title  string   `json:"title"`
	Names  []string `json:"names"`
}

func (b *booksServer) unclear() []unclearBook {
	b.t.Helper()
	var listed []unclearBook
	if err := json.Unmarshal([]byte(b.get("/admin/books/unclear-authors")), &listed); err != nil {
		b.t.Fatal(err)
	}
	return listed
}

var ravenFile = storyGraphFile(storyGraphRow("Korppi ja kultakuoriainen", "Eero Ahmavaara, Edgar Allan Poe", "", "read"))

func TestUnclearAuthorsListsTheRowsOwnNames(t *testing.T) {
	b := newBooksServer(t)
	b.importFile(storyGraphFile(
		storyGraphRow("Korppi ja kultakuoriainen", "Eero Ahmavaara, Edgar Allan Poe", "", "read"),
		storyGraphRow("The Plague", "Albert Camus", camusISBN, "read"),
		storyGraphRow("Nameless", "", "", "read"),
	))
	listed := b.unclear()
	if len(listed) != 2 {
		t.Fatalf("unclear = %+v", listed)
	}
	raven := listed[0]
	if raven.Title != "Korppi ja kultakuoriainen" || raven.ItemID != b.idOf("Korppi ja kultakuoriainen") || !slices.Equal(raven.Names, []string{"Eero Ahmavaara", "Edgar Allan Poe"}) {
		t.Errorf("raven = %+v", raven)
	}
	if nameless := listed[1]; nameless.Title != "Nameless" || nameless.Names == nil || len(nameless.Names) != 0 {
		t.Errorf("nameless = %+v", nameless)
	}
	if strings.TrimSpace(newBooksServer(t).get("/admin/books/unclear-authors")) != "[]" {
		t.Error("nothing unclear is not []")
	}
}

func TestABookAddedByHandHasNoRowToBeUnclearAbout(t *testing.T) {
	b := newBooksServer(t)
	b.item(kind.Book, "Added by hand")
	if listed := b.unclear(); len(listed) != 0 {
		t.Errorf("unclear = %+v", listed)
	}
}

func TestADismissedBookIsNotUnclear(t *testing.T) {
	b := newBooksServer(t)
	b.importFile(ravenFile)
	b.send("PATCH", fmt.Sprintf("/admin/items/%d/entry", b.idOf("Korppi ja kultakuoriainen")), `{"dismissal":"dismissed"}`)
	if listed := b.unclear(); len(listed) != 0 {
		t.Errorf("unclear = %+v", listed)
	}
}

func TestARowThatWentFromOneNameToSeveralStaysUnclear(t *testing.T) {
	b := newBooksServer(t)
	b.importFile(storyGraphFile(storyGraphRow("Korppi ja kultakuoriainen", "Edgar Allan Poe", "", "read")))
	if listed := b.unclear(); len(listed) != 0 {
		t.Fatalf("unclear = %+v", listed)
	}
	b.importFile(ravenFile)
	listed := b.unclear()
	if len(listed) != 1 || !slices.Equal(listed[0].Names, []string{"Eero Ahmavaara", "Edgar Allan Poe"}) {
		t.Errorf("unclear = %+v", listed)
	}
}

type creditsAnswer struct {
	Main      string   `json:"main"`
	With      []string `json:"with"`
	SettledBy string   `json:"settledBy"`
}

func (b *booksServer) setCredits(id int64, body string) (int, string) {
	return call(b.t, b.srv, "PUT", fmt.Sprintf("/admin/books/%d/credits", id), token, body)
}

func TestApSettlesCreditsForEveryVersionAndTheAuthorsFollowAtOnce(t *testing.T) {
	b := newBooksServer(t)
	b.importFile(storyGraphFile(
		storyGraphRow("Korppi ja kultakuoriainen", "Eero Ahmavaara, Edgar Allan Poe", "", "read"),
		storyGraphRow("Corbeau", "Eero Ahmavaara, Edgar Allan Poe", "", "to-read"),
	))
	raven, corbeau := b.idOf("Korppi ja kultakuoriainen"), b.idOf("Corbeau")
	b.makeVersionOf(corbeau, raven)

	code, body := b.setCredits(raven, `{"main":"Edgar Allan Poe","with":[]}`)
	if code != http.StatusOK {
		t.Fatalf("credits: %d %s", code, body)
	}
	var settled creditsAnswer
	if err := json.Unmarshal([]byte(body), &settled); err != nil || settled.Main != "Edgar Allan Poe" || settled.SettledBy != "ap" || settled.With == nil || len(settled.With) != 0 {
		t.Errorf("answer = %s (%v)", body, err)
	}
	for _, id := range []int64{raven, corbeau} {
		var by string
		if err := b.d.QueryRow(`
			SELECT r.type FROM relation r JOIN item a ON a.id = r.to_id WHERE r.from_id = ? AND a.slug = 'edgar-allan-poe'`, id).Scan(&by); err != nil || by != "by" {
			t.Errorf("book %d: link to Poe = %q (%v)", id, by, err)
		}
	}
	b.wantStatus("edgar-allan-poe", kind.Read)
	if listed := b.unclear(); len(listed) != 0 {
		t.Errorf("still unclear: %+v", listed)
	}
}

func (b *booksServer) keyOf(itemID int64) record.Identity {
	b.t.Helper()
	var stored string
	if err := b.d.QueryRow(`SELECT source || ':' || external_id FROM item_identity WHERE item_id = ? ORDER BY id LIMIT 1`, itemID).Scan(&stored); err != nil {
		b.t.Fatal(err)
	}
	key, err := record.ParseIdentity(stored)
	if err != nil {
		b.t.Fatal(err)
	}
	return key
}

func (b *booksServer) makeVersionOf(bookID, sameWorkAs int64) {
	b.t.Helper()
	var work string
	err := b.d.QueryRow(`SELECT json_extract(data, '$.work') FROM record_claim WHERE source = ? AND external_id = ?`, record.SourceBookVersion, b.keyOf(sameWorkAs).String()).Scan(&work)
	if err != nil {
		b.t.Fatal(err)
	}
	version := record.Identity{Source: record.SourceBookVersion, ExternalID: b.keyOf(bookID).String()}
	err = b.st.WriteBooks(b.t.Context(), func(w *store.BookWriter) error {
		return w.PutClaim(b.t.Context(), version, reading.BookVersion{Work: work})
	})
	if err != nil {
		b.t.Fatal(err)
	}
}

func TestCreditsNameAMainAuthorWhoIsNotAlsoACoAuthor(t *testing.T) {
	b := newBooksServer(t)
	b.importFile(ravenFile)
	raven := b.idOf("Korppi ja kultakuoriainen")
	game := b.item(kind.Game, "Hades")
	b.wantUnchangedBy("refused credits", func() {
		for name, c := range map[string]struct {
			id   int64
			body string
			want int
		}{
			"an empty main name":          {raven, `{"main":"","with":[]}`, http.StatusUnprocessableEntity},
			"a main name without letters": {raven, `{"main":" - ","with":[]}`, http.StatusUnprocessableEntity},
			"no main name":                {raven, `{"with":["Edgar Allan Poe"]}`, http.StatusUnprocessableEntity},
			"main also in with":           {raven, `{"main":"Edgar Allan Poe","with":["edgar allan poe"]}`, http.StatusUnprocessableEntity},
			"an item that is not a book":  {game, `{"main":"Edgar Allan Poe"}`, http.StatusUnprocessableEntity},
			"an item that is not there":   {9999, `{"main":"Edgar Allan Poe"}`, http.StatusNotFound},
			"unknown fields":              {raven, `{"main":"Edgar Allan Poe","settledBy":"import"}`, http.StatusBadRequest},
			"a body that is not json":     {raven, `Poe`, http.StatusBadRequest},
		} {
			if code, body := b.setCredits(c.id, c.body); code != c.want {
				t.Errorf("%s: %d %s, want %d", name, code, body, c.want)
			}
		}
	})
}

func TestANameApDroppedDoesNotComeBackAtTheNextImport(t *testing.T) {
	b := newBooksServer(t)
	b.importFile(ravenFile)
	raven := b.idOf("Korppi ja kultakuoriainen")
	if code, body := b.setCredits(raven, `{"main":"Edgar Allan Poe","with":[]}`); code != http.StatusOK {
		t.Fatalf("credits: %d %s", code, body)
	}
	b.backdate()
	b.wantUnchangedBy("the next import", func() { b.importFile(ravenFile) })
	var linked int
	b.d.QueryRow(`SELECT count(*) FROM relation r JOIN item a ON a.id = r.to_id WHERE r.from_id = ? AND a.slug = 'eero-ahmavaara'`, raven).Scan(&linked)
	if linked != 0 {
		t.Error("the dropped author is linked again")
	}
	if listed := b.unclear(); len(listed) != 0 {
		t.Errorf("unclear = %+v", listed)
	}
}

type answerView struct {
	Problems []string `json:"problems"`
}

func (b *booksServer) answered(id int64, body string) answerView {
	b.t.Helper()
	code, answer := b.answer(id, body)
	var view answerView
	if code != http.StatusOK || json.Unmarshal([]byte(answer), &view) != nil || view.Problems == nil {
		b.t.Fatalf("answer: %d %s", code, answer)
	}
	return view
}

func TestAnAnswerWithNothingToSayHasNoProblems(t *testing.T) {
	b := newBooksServer(t)
	plague, held := b.swapped()
	if view := b.answered(held.ID, fmt.Sprintf(`{"decision":"same-entry","itemId":%d}`, plague)); len(view.Problems) != 0 {
		t.Errorf("problems = %v", view.Problems)
	}
}

func TestAFailedRulePassAfterASavedAnswerSaysTheAnswerIsSaved(t *testing.T) {
	b := newBooksServer(t)
	_, held := b.swapped()
	b.shelves.broken = errors.New("the rules stopped")
	b.authors.broken = b.shelves.broken
	code, body := b.answer(held.ID, `{"decision":"another-version"}`)
	if code != http.StatusInternalServerError || !strings.Contains(body, "saved") || strings.Contains(body, "internal error") || strings.Contains(body, "import") {
		t.Errorf("answer: %d %s", code, body)
	}
	if len(b.held()) != 0 || b.idOf("Rutto") == 0 {
		t.Error("the answer was not kept")
	}
	if code, _ := b.answer(held.ID, `{"decision":"another-version"}`); code != http.StatusNotFound {
		t.Errorf("a retry: %d", code)
	}
}

func TestAFailedRulePassStillTellsWhatGaveWay(t *testing.T) {
	b := newBooksServer(t)
	plague, held := b.swappedAfterApsOwnChoices()
	b.shelves.broken = errors.New("the rules stopped")
	code, body := b.answer(held.ID, fmt.Sprintf(`{"decision":"same-entry","itemId":%d}`, plague))
	var failure struct {
		Error    string   `json:"error"`
		Problems []string `json:"problems"`
	}
	if err := json.Unmarshal([]byte(body), &failure); err != nil || code != http.StatusInternalServerError || !strings.Contains(failure.Error, "saved") {
		t.Fatalf("answer: %d %s", code, body)
	}
	want := []string{
		"Rutto: moved to read on the book site, but dropped was chosen in the log after that and stays",
		"Rutto: its edition changed on the book site, so the one chosen in the log gave way",
	}
	if !slices.Equal(failure.Problems, want) {
		t.Errorf("problems = %q, want %q", failure.Problems, want)
	}
}

func TestAFailedRulePassAfterSavedCreditsSaysTheyAreSaved(t *testing.T) {
	b := newBooksServer(t)
	b.importFile(ravenFile)
	b.authors.broken = errors.New("the rules stopped")
	code, body := b.setCredits(b.idOf("Korppi ja kultakuoriainen"), `{"main":"Edgar Allan Poe"}`)
	if code != http.StatusInternalServerError || !strings.Contains(body, "saved") || strings.Contains(body, "internal error") || strings.Contains(body, "import") {
		t.Errorf("credits: %d %s", code, body)
	}
	if listed := b.unclear(); len(listed) != 0 {
		t.Errorf("the credits were not kept: %+v", listed)
	}
}

func (b *booksServer) holdDay(id int64, day string) {
	b.t.Helper()
	if _, err := b.d.Exec(`UPDATE held_book_row SET held_on = ? WHERE id = ?`, day, id); err != nil {
		b.t.Fatal(err)
	}
}

func (b *booksServer) swappedAfterApsOwnChoices() (plague int64, held heldView) {
	b.t.Helper()
	b.importFile(storyGraphFile(storyGraphRow("The Plague", "Albert Camus", camusISBN, "to-read")))
	plague = b.idOf("The Plague")
	b.importFile(storyGraphFile(storyGraphRow("Rutto", "Albert Camus", ruttoISBN, "read")))
	held = b.held()[0]
	b.send("PATCH", fmt.Sprintf("/admin/items/%d/entry", plague), `{"status":"dropped"}`)
	err := b.st.ChooseEdition(b.t.Context(), plague, reading.BookEdition{Title: "The Plague, Penguin", ISBN: camusISBN, ChosenOn: reading.EditionTyped})
	if err != nil {
		b.t.Fatal(err)
	}
	return plague, held
}

func TestAHeldRowRemembersTheDayItWasFirstHeld(t *testing.T) {
	b := newBooksServer(t)
	_, held := b.swapped()
	var day string
	b.d.QueryRow(`SELECT held_on FROM held_book_row WHERE id = ?`, held.ID).Scan(&day)
	if want := time.Now().UTC().Format(time.DateOnly); day != want {
		t.Errorf("held on %q, want %s", day, want)
	}
}

func TestAnAnswerDatesTheShelfWithTheDayTheRowWasHeld(t *testing.T) {
	t.Run("ap chose after that day, so ap's word stands", func(t *testing.T) {
		b := newBooksServer(t)
		plague, held := b.swappedAfterApsOwnChoices()
		b.holdDay(held.ID, "2020-01-01")
		view := b.answered(held.ID, fmt.Sprintf(`{"decision":"same-entry","itemId":%d}`, plague))
		b.wantStatus("the-plague", kind.Dropped)
		if !problemNamed(view.Problems, "Rutto: moved to read on the book site, but dropped was chosen in the log after that and stays") {
			t.Errorf("problems = %v, want one saying ap's status stays", view.Problems)
		}
	})
	t.Run("the site moved after ap chose, so the site's word stands", func(t *testing.T) {
		b := newBooksServer(t)
		plague, held := b.swappedAfterApsOwnChoices()
		b.holdDay(held.ID, "2099-01-01")
		view := b.answered(held.ID, fmt.Sprintf(`{"decision":"same-entry","itemId":%d}`, plague))
		b.wantStatus("the-plague", kind.Read)
		if !problemNamed(view.Problems, "Rutto: dropped, chosen in the log, gave way to read from the book site") {
			t.Errorf("problems = %v, want one saying ap's status gave way", view.Problems)
		}
	})
}

func problemNamed(problems []string, part string) bool {
	return slices.ContainsFunc(problems, func(problem string) bool { return strings.Contains(problem, part) })
}

func TestAnAnswerReplacesApsEditionLikeAnImportAndSaysSo(t *testing.T) {
	b := newBooksServer(t)
	plague, held := b.swappedAfterApsOwnChoices()
	view := b.answered(held.ID, fmt.Sprintf(`{"decision":"same-entry","itemId":%d}`, plague))
	if !problemNamed(view.Problems, "its edition changed on the book site") {
		t.Errorf("problems = %v", view.Problems)
	}
	item, err := b.st.GetItem(t.Context(), plague)
	if err != nil || item.Verdicts.Values["title"] != "Rutto" {
		t.Errorf("title = %v (%v)", item.Verdicts.Values["title"], err)
	}
	if kept := tableOf(t, b.d, `SELECT data FROM record_observation WHERE about_source = 'book-edition' AND signal = 'claim-removed'`); len(kept) != 1 || !strings.Contains(kept[0], "Penguin") {
		t.Errorf("ap's edition was not kept as an observation: %v", kept)
	}
}

const (
	campbellISBN = "9780140449266"
)

var (
	twoSwapsFirst  = storyGraphRow("Rutto", "Albert Camus", ruttoISBN, "read")
	twoSwapsSecond = storyGraphRow("Pesti", "Albert Camus", campbellISBN, "read")
	twoSwapsFile   = storyGraphFile(twoSwapsFirst, twoSwapsSecond)
)

func (b *booksServer) twoRowsHeldForOneBook() (plague int64, first, second heldView) {
	b.t.Helper()
	b.importFile(storyGraphFile(storyGraphRow("The Plague", "Albert Camus", camusISBN, "read")))
	plague = b.idOf("The Plague")
	b.importFile(twoSwapsFile)
	held := b.held()
	if len(held) != 2 || held[0].Title != "Rutto" || held[1].Title != "Pesti" || len(held[0].Candidates) != 1 || len(held[1].Candidates) != 1 {
		b.t.Fatalf("held = %+v", held)
	}
	return plague, held[0], held[1]
}

func TestABookThatTookARowIsNoCandidateForTheOthers(t *testing.T) {
	b := newBooksServer(t)
	plague, first, second := b.twoRowsHeldForOneBook()
	b.answered(first.ID, fmt.Sprintf(`{"decision":"same-entry","itemId":%d}`, plague))

	left := b.held()
	if len(left) != 1 || left[0].ID != second.ID || len(left[0].Candidates) != 0 {
		t.Fatalf("held = %+v, want the second row without candidates", left)
	}
	if code, body := b.answer(second.ID, fmt.Sprintf(`{"decision":"same-entry","itemId":%d}`, plague)); code != http.StatusUnprocessableEntity {
		t.Errorf("the book taken twice: %d %s", code, body)
	}
	b.answered(second.ID, `{"decision":"another-version"}`)
	if len(b.held()) != 0 {
		t.Error("rows still held")
	}
	if b.idOf("The Plague") != plague || b.idOf("Pesti") == plague {
		t.Error("the books are not as answered")
	}
	b.backdate()
	b.wantUnchangedBy("the same file again", func() { b.importFile(twoSwapsFile) })
	if len(b.held()) != 0 {
		t.Errorf("held again: %+v", b.held())
	}
}

func TestAnUnansweredRowIsLoggedByTheNextImportOnceItsBookIsTaken(t *testing.T) {
	b := newBooksServer(t)
	plague, first, _ := b.twoRowsHeldForOneBook()
	b.answered(first.ID, fmt.Sprintf(`{"decision":"same-entry","itemId":%d}`, plague))
	report := b.importFile(twoSwapsFile)
	if report.Counts["books-held"] != 0 || report.Counts["books-added"] != 1 || report.Counts["books-unchanged"] != 1 {
		t.Errorf("counts = %v", report.Counts)
	}
	if len(b.held()) != 0 || b.idOf("Pesti") == plague {
		t.Error("the unanswered row was not logged as a book of its own")
	}
}

func TestACandidateShowsItsStatusAndWhetherItIsDismissed(t *testing.T) {
	b := newBooksServer(t)
	plague, held := b.swapped()
	if got := b.held()[0].Candidates[0]; got.Status != kind.Read || got.Dismissal != "kept" {
		t.Errorf("candidate = %+v", got)
	}
	b.send("PATCH", fmt.Sprintf("/admin/items/%d/entry", plague), `{"status":"dropped","dismissal":"dismissed"}`)
	if got := b.held(); len(got) != 1 || got[0].ID != held.ID || got[0].Candidates[0].Status != kind.Dropped || got[0].Candidates[0].Dismissal != "dismissed" {
		t.Errorf("held = %+v", got)
	}
}

func TestCreditsRefuseABlankNameAndTheSamePersonTwice(t *testing.T) {
	b := newBooksServer(t)
	b.importFile(ravenFile)
	raven := b.idOf("Korppi ja kultakuoriainen")
	b.wantUnchangedBy("refused credits", func() {
		for name, body := range map[string]string{
			"a blank name in with":     `{"main":"Edgar Allan Poe","with":[""]}`,
			"a name without letters":   `{"main":"Edgar Allan Poe","with":[" - "]}`,
			"one person twice in with": `{"main":"Edgar Allan Poe","with":["Eero Ahmavaara","eero  ahmavaara"]}`,
		} {
			if code, answer := b.setCredits(raven, body); code != http.StatusUnprocessableEntity {
				t.Errorf("%s: %d %s", name, code, answer)
			}
		}
	})
}
