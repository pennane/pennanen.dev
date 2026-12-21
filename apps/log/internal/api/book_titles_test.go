package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/api"
	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/books"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/syncs"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

type uncheckedWork struct {
	WorkID        int64    `json:"workId"`
	ItemID        int64    `json:"itemId"`
	Title         string   `json:"title"`
	Authors       []string `json:"authors"`
	EnglishTitle  string   `json:"englishTitle"`
	OriginalTitle string   `json:"originalTitle"`
	FirstYear     string   `json:"firstYear"`
}

func (b *booksServer) unchecked() []uncheckedWork {
	b.t.Helper()
	var works []uncheckedWork
	if err := json.Unmarshal([]byte(b.get("/admin/books/unchecked-titles")), &works); err != nil || works == nil {
		b.t.Fatalf("works = %v (%v)", works, err)
	}
	return works
}

func (b *booksServer) workOf(bookID int64) int64 {
	b.t.Helper()
	var workID int64
	if err := b.d.QueryRow(`SELECT to_id FROM relation WHERE type = ? AND from_id = ?`, kind.LinkVersionOf, bookID).Scan(&workID); err != nil {
		b.t.Fatal(err)
	}
	return workID
}

func (b *booksServer) matchToThePlague(bookID int64, work reading.WikidataWork) {
	b.t.Helper()
	workID := b.workOf(bookID)
	if err := b.st.WriteBooks(b.t.Context(), func(w *store.BookWriter) error {
		_, err := w.MatchWhileOpen(b.t.Context(), workID, record.Identity{Source: record.SourceWikidata, ExternalID: "Q207516"}, work)
		return err
	}); err != nil {
		b.t.Fatal(err)
	}
}

var plagueOnWikidata = reading.WikidataWork{EnglishTitle: "The Plague", OriginalTitle: "La peste", FirstYear: "1947"}

func (b *booksServer) accept(id int64) (int, string) {
	return call(b.t, b.srv, "POST", fmt.Sprintf("/admin/books/%d/titles/accept", id), token, "")
}

func TestAWorkWithTwoVersionsIsListedOnceUntilApAccepts(t *testing.T) {
	b := newBooksServer(t)
	b.importFile(storyGraphFile(storyGraphRow("The Plague", "Albert Camus", camusISBN, "read"), storyGraphRow("Rutto", "Albert Camus", ruttoISBN, "read"), storyGraphRow("Linna", "Franz Kafka", kafkaISBN, "read")))
	plague, rutto := b.idOf("The Plague"), b.idOf("Rutto")
	b.matchToThePlague(plague, plagueOnWikidata)
	b.matchToThePlague(rutto, plagueOnWikidata)

	works := b.unchecked()
	if len(works) != 1 || works[0].WorkID != b.workOf(rutto) || works[0].EnglishTitle != "The Plague" || works[0].OriginalTitle != "La peste" || works[0].FirstYear != "1947" || !slices.Equal(works[0].Authors, []string{"Albert Camus"}) {
		t.Fatalf("unchecked = %+v", works)
	}
	if code, body := b.accept(works[0].WorkID); code != http.StatusNoContent {
		t.Fatalf("accept: %d %s", code, body)
	}
	if left := b.unchecked(); len(left) != 0 {
		t.Errorf("still unchecked: %+v", left)
	}

	if _, err := b.d.Exec(`UPDATE record_claim SET data = replace(data, 'The Plague', 'Pest') WHERE source = ?`, record.SourceWikidata); err != nil {
		t.Fatal(err)
	}
	b.wantUnchangedBy("accepting again", func() { b.accept(works[0].WorkID) })
	work, err := b.st.GetItem(t.Context(), works[0].WorkID)
	if err != nil {
		t.Fatal(err)
	}
	for field, want := range map[string]string{kind.FieldEnglishTitle: "The Plague", kind.FieldOriginalTitle: "La peste", kind.FieldFirstYear: "1947"} {
		if work.Verdicts.Values[field] != want || work.Verdicts.SourceOf[field] != record.SourceAP {
			t.Errorf("%s = %v by %s", field, work.Verdicts.Values[field], work.Verdicts.SourceOf[field])
		}
	}
}

func TestADismissedBooksTitlesNeedNoChecking(t *testing.T) {
	b := newBooksServer(t)
	b.importFile(plagueFile)
	plague := b.idOf("The Plague")
	b.matchToThePlague(plague, plagueOnWikidata)
	dismissed := store.Dismissed
	if err := b.st.ChangeEntry(t.Context(), plague, store.EntryChange{Dismissal: &dismissed}); err != nil {
		t.Fatal(err)
	}
	if works := b.unchecked(); len(works) != 0 {
		t.Errorf("unchecked = %+v", works)
	}
}

func TestOnlyAWorksTitlesAreAccepted(t *testing.T) {
	b := newBooksServer(t)
	b.importFile(plagueFile)
	if code, body := b.accept(b.idOf("The Plague")); code != http.StatusUnprocessableEntity {
		t.Errorf("a book: %d %s", code, body)
	}
	if code, body := b.accept(987654); code != http.StatusNotFound {
		t.Errorf("nothing: %d %s", code, body)
	}
}

func TestTheTitleRoutesNeedTheAdminToken(t *testing.T) {
	b := newBooksServer(t)
	for path, method := range map[string]string{"/admin/books/unchecked-titles": "GET", "/admin/books/1/titles/accept": "POST"} {
		if code, _ := call(t, b.srv, method, path, "", ""); code != http.StatusUnauthorized {
			t.Errorf("%s %s without a token: %d", method, path, code)
		}
	}
}

func TestFactsAreLookedUpAfterAnImportAndAnAnswer(t *testing.T) {
	b := newBooksServer(t)
	started := make(chan struct{}, 4)
	facts, err := syncs.New(t.Context(), books.FactsSyncName, books.AuthorProposer.Source, func(context.Context, *syncs.Progress) error {
		started <- struct{}{}
		return nil
	}, b.st, nil)
	if err != nil {
		t.Fatal(err)
	}
	b.srv.Close()
	b.srv = httptest.NewServer((&api.Server{Store: b.st, AdminToken: token, Syncs: []*syncs.Sync{facts}}).Handler())
	defer b.srv.Close()
	wantStarted := func(after string) {
		t.Helper()
		select {
		case <-started:
		case <-time.After(5 * time.Second):
			t.Fatalf("not started after %s", after)
		}
		for facts.Last().State == syncs.Running {
			time.Sleep(time.Millisecond)
		}
	}
	b.importFile(plagueFile)
	wantStarted("an import")
	b.importFile(ruttoFile)
	wantStarted("a second import")
	b.answered(b.held()[0].ID, `{"decision":"another-version"}`)
	wantStarted("an answer")
}

func TestNoMatchOnAnotherCatalogueKeepsABooksKeyAndMainVersion(t *testing.T) {
	b := newBooksServer(t)
	b.importFile(plagueFile)
	plague := b.idOf("The Plague")
	if err := b.st.SetMainVersion(t.Context(), plague); err != nil {
		t.Fatal(err)
	}
	key := b.keyOf(plague)
	mainVersions := tableOf(t, b.d, `SELECT * FROM record_claim WHERE source = 'main-version'`)
	for _, catalogue := range []string{"igdb", "tmdb"} {
		call(t, b.srv, "PUT", fmt.Sprintf("/admin/items/%d/%s/none", plague, catalogue), token, "")
	}
	if got := b.keyOf(plague); got != key {
		t.Errorf("key = %s, was %s", got, key)
	}
	if got := tableOf(t, b.d, `SELECT * FROM record_claim WHERE source = 'main-version'`); len(got) != 1 || !slices.Equal(got, mainVersions) {
		t.Errorf("main versions = %v, were %v", got, mainVersions)
	}
}

func TestAFirstYearFromOpenLibraryIsUncheckedUntilApAccepts(t *testing.T) {
	b := newBooksServer(t)
	b.importFile(plagueFile)
	work := b.workOf(b.idOf("The Plague"))
	key := b.keyOf(work)
	if err := b.st.WriteBooks(t.Context(), func(w *store.BookWriter) error {
		return w.PutClaim(t.Context(), record.Identity{Source: record.SourceOpenLibrary, ExternalID: key.String()}, reading.OpenLibraryWork{FirstYear: "1948"})
	}); err != nil {
		t.Fatal(err)
	}
	works := b.unchecked()
	if len(works) != 1 || works[0].WorkID != work || works[0].FirstYear != "1948" || works[0].EnglishTitle != "" {
		t.Fatalf("unchecked = %+v", works)
	}
	if code, body := b.accept(work); code != http.StatusNoContent {
		t.Fatalf("accept: %d %s", code, body)
	}
	if left := b.unchecked(); len(left) != 0 {
		t.Errorf("still unchecked: %+v", left)
	}
}

func TestAFirstYearFromWikidataAloneNeedsNoChecking(t *testing.T) {
	b := newBooksServer(t)
	b.importFile(plagueFile)
	b.matchToThePlague(b.idOf("The Plague"), reading.WikidataWork{FirstYear: "1947"})
	if works := b.unchecked(); len(works) != 0 {
		t.Errorf("unchecked = %+v", works)
	}
}
