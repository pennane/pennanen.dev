package api_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

func (b *booksServer) slugOf(itemID int64) string {
	b.t.Helper()
	var slug string
	if err := b.d.QueryRow(`SELECT slug FROM item WHERE id = ?`, itemID).Scan(&slug); err != nil {
		b.t.Fatal(err)
	}
	return slug
}

func (b *booksServer) fixAddress(itemID int64) {
	b.t.Helper()
	if _, err := b.d.Exec(`UPDATE item SET slug_standing = ? WHERE id = ?`, world.SlugFixed, itemID); err != nil {
		b.t.Fatal(err)
	}
}

func (b *booksServer) wantGone(workID int64) {
	b.t.Helper()
	if n := b.count(`SELECT count(*) FROM item WHERE id = ?`, workID); n != 0 {
		b.t.Errorf("work %d is still there", workID)
	}
	if n := b.count(`SELECT count(*) FROM claim WHERE item_id = ?`, workID); n != 0 {
		b.t.Errorf("work %d still has %d claims", workID, n)
	}
	if claimed, works := b.count(`SELECT count(*) FROM record_claim WHERE source = ?`, record.SourceBookWork), b.count(`SELECT count(*) FROM item WHERE kind = ?`, kind.Work); claimed != works {
		b.t.Errorf("%d works are claimed, %d are in the log", claimed, works)
	}
}

func (b *booksServer) wantHeldAsOneWork(collection, workID int64, versions ...int64) {
	b.t.Helper()
	if contents := b.edition(collection).Contents; len(contents) != 1 || contents[0].WorkID != workID {
		b.t.Errorf("contents = %+v, want work %d", contents, workID)
	}
	for _, version := range versions {
		if also := b.edition(version).AlsoIn; len(also) != 1 || also[0].BookID != collection {
			b.t.Errorf("book %d is also in %+v, want %d", version, also, collection)
		}
	}
	another := b.added(`{"typed":{"title":"Erään koiran tutkimuksia","author":"Franz Kafka"}}`)
	b.put(fmt.Sprintf("/admin/books/%d/contents", another), `[{"title":"Muodonmuutos"}]`, http.StatusOK)
	if contents := b.edition(another).Contents; len(contents) != 1 || contents[0].WorkID != workID {
		b.t.Errorf("contents by title = %+v, want work %d", contents, workID)
	}
}

func TestAWorkLeftWithoutVersionsByAJoinGivesWayToTheOtherWork(t *testing.T) {
	b := newBooksServer(t)
	stories := b.added(`{"typed":{"title":"Kertomukset","author":"Franz Kafka"}}`)
	print := b.added(`{"typed":{"title":"Muodonmuutos","author":"Franz Kafka"}}`)
	audio := b.added(`{"typed":{"title":"Muodonmuutos","author":"Franz Kafka","format":"audio"}}`)
	old, kept := b.workOf(print), b.workOf(audio)
	shorter := b.slugOf(old)
	if b.slugOf(kept) == shorter {
		t.Fatalf("both works are at %s", shorter)
	}
	b.put(fmt.Sprintf("/admin/books/%d/contents", stories), fmt.Sprintf(`[{"bookId":%d}]`, print), http.StatusOK)

	if problems := b.work(print, fmt.Sprintf(`{"decision":"same-work-as","bookId":%d}`, audio)); len(problems) != 0 {
		t.Errorf("problems = %q", problems)
	}
	b.wantGone(old)
	if got := b.slugOf(kept); got != shorter {
		t.Errorf("the work is at %s, want the shorter %s", got, shorter)
	}
	b.wantHeldAsOneWork(stories, kept, print, audio)
}

func TestSeparatingAWorksOnlyVersionKeepsItsAddressAndItsCollections(t *testing.T) {
	b := newBooksServer(t)
	stories := b.added(`{"typed":{"title":"Kertomukset","author":"Franz Kafka"}}`)
	metamorphosis := b.added(`{"typed":{"title":"Muodonmuutos","author":"Franz Kafka"}}`)
	old := b.workOf(metamorphosis)
	address := b.slugOf(old)
	b.setEnglishTitle(metamorphosis, "The Metamorphosis")
	b.put(fmt.Sprintf("/admin/books/%d/contents", stories), fmt.Sprintf(`[{"bookId":%d}]`, metamorphosis), http.StatusOK)

	if problems := b.work(metamorphosis, `{"decision":"separate"}`); len(problems) != 0 {
		t.Errorf("problems = %q", problems)
	}
	separated := b.workOf(metamorphosis)
	if separated == old {
		t.Fatal("still the same work")
	}
	b.wantGone(old)
	if got := b.slugOf(separated); got != address {
		t.Errorf("the book is at %s, want %s", got, address)
	}
	if got := b.shown(metamorphosis)[kind.FieldEnglishTitle]; got != "The Metamorphosis" {
		t.Errorf("english title = %v, want ap's own kept", got)
	}
	b.wantHeldAsOneWork(stories, separated, metamorphosis)
}

func TestAFixedAddressWinsAJoinAndALostOneIsTold(t *testing.T) {
	b := newBooksServer(t)
	print := b.added(`{"typed":{"title":"Muodonmuutos","author":"Franz Kafka"}}`)
	audio := b.added(`{"typed":{"title":"Muodonmuutos","author":"Franz Kafka","format":"audio"}}`)
	english := b.added(`{"typed":{"title":"Metamorphosis","author":"Franz Kafka"}}`)
	fixed := b.slugOf(b.workOf(audio))
	b.fixAddress(b.workOf(audio))

	if problems := b.work(audio, fmt.Sprintf(`{"decision":"same-work-as","bookId":%d}`, print)); len(problems) != 0 {
		t.Errorf("a fixed address taken over: problems = %q", problems)
	}
	if got := b.slugOf(b.workOf(print)); got != fixed {
		t.Errorf("the work is at %s, want the fixed %s", got, fixed)
	}

	kept := b.slugOf(b.workOf(english))
	b.fixAddress(b.workOf(english))
	problems := b.work(print, fmt.Sprintf(`{"decision":"same-work-as","bookId":%d}`, english))
	want := fmt.Sprintf("Muodonmuutos: /log/book/%s is gone, since it is the same work as /log/book/%s", fixed, kept)
	if !slices.Contains(problems, want) {
		t.Errorf("problems = %q, want %q", problems, want)
	}
	if got := b.slugOf(b.workOf(print)); got != kept {
		t.Errorf("the work is at %s, want %s", got, kept)
	}
}

func TestDeletingOrCorrectingABookWaitsForTheBooks(t *testing.T) {
	b := newBooksServer(t)
	lord := b.added(`{"typed":{"title":"The Lord of the Rings","author":"J. R. R. Tolkien"}}`)
	for _, write := range []struct {
		method, path, body string
		want               int
	}{
		{"PATCH", fmt.Sprintf("/admin/items/%d/fields", lord), `{"english_title":"The Lord of the Rings"}`, http.StatusOK},
		{"DELETE", fmt.Sprintf("/admin/items/%d", lord), "", http.StatusNoContent},
	} {
		release := b.st.HoldBooks()
		answered := make(chan int, 1)
		go func() {
			code, _ := call(t, b.srv, write.method, write.path, token, write.body)
			answered <- code
		}()
		var code int
		select {
		case code = <-answered:
			t.Errorf("%s %s answered %d while the books were held", write.method, write.path, code)
			release()
		case <-time.After(200 * time.Millisecond):
			release()
			code = <-answered
		}
		if code != write.want {
			t.Errorf("%s %s: %d, want %d", write.method, write.path, code, write.want)
		}
	}

	hades := b.item(kind.Game, "Hades")
	release := b.st.HoldBooks()
	defer release()
	answered := make(chan int, 1)
	go func() {
		code, _ := call(t, b.srv, "PATCH", fmt.Sprintf("/admin/items/%d/fields", hades), token, `{"title":"Hades II"}`)
		answered <- code
	}()
	select {
	case code := <-answered:
		if code != http.StatusOK {
			t.Errorf("a game: %d", code)
		}
	case <-time.After(5 * time.Second):
		t.Error("a game waited for the books")
	}
}

func TestAFailedAuthorRuleAfterAWorkDecisionStillTellsWhatGaveWay(t *testing.T) {
	b := newBooksServer(t)
	taru := b.added(`{"typed":{"title":"Taru sormusten herrasta","author":"J. R. R. Tolkien"}}`)
	lord := b.added(`{"typed":{"title":"The Lord of the Rings","author":"J. R. R. Tolkien"}}`)
	b.setEnglishTitle(taru, "Lord of the Rings")
	b.setEnglishTitle(lord, "The Lord of the Rings")
	b.put(fmt.Sprintf("/admin/books/%d/main", lord), ``, http.StatusOK)
	b.authors.broken = errors.New("the rules stopped")

	body := b.put(fmt.Sprintf("/admin/books/%d/work", taru), fmt.Sprintf(`{"decision":"same-work-as","bookId":%d}`, lord), http.StatusInternalServerError)
	var answer struct {
		Error    string   `json:"error"`
		Problems []string `json:"problems"`
	}
	if err := json.Unmarshal([]byte(body), &answer); err != nil || answer.Error == "" || len(answer.Problems) != 1 {
		t.Errorf("answer = %s (%v)", body, err)
	}
	if b.workOf(taru) != b.workOf(lord) {
		t.Error("the decision was not saved")
	}
}

func TestAddingABookAlreadyInTheLogAsAnotherWorksVersionIsAConflict(t *testing.T) {
	b := newBooksServer(t)
	b.knowCatalogues()
	taru := b.added(`{"ref":"finna:helmet.1"}`)
	hobitti := b.added(`{"typed":{"title":"Hobitti","author":"J. R. R. Tolkien"}}`)
	b.wantUnchangedBy("a conflicting add", func() {
		if code, body := call(t, b.srv, "POST", "/admin/items/from-book", token, fmt.Sprintf(`{"ref":"finna:helmet.1","sameWorkAs":%d}`, hobitti)); code != http.StatusConflict {
			t.Errorf("another work: %d %s", code, body)
		}
	})
	lord := b.added(fmt.Sprintf(`{"typed":{"title":"The Lord of the Rings","author":"J. R. R. Tolkien"},"sameWorkAs":%d}`, taru))
	if code, id := b.add(fmt.Sprintf(`{"ref":"finna:helmet.1","sameWorkAs":%d}`, lord)); code != http.StatusOK || id != taru {
		t.Errorf("the same work: %d %d, want 200 %d", code, id, taru)
	}
}

func TestAnEditionFromElsewhereForgetsTheFinnaRecord(t *testing.T) {
	b := newBooksServer(t)
	b.knowCatalogues()
	taru := b.added(`{"ref":"finna:helmet.1"}`)
	hobitti := b.added(`{"ref":"finna:helmet.2"}`)
	records := func(bookID int64) int {
		t.Helper()
		return b.count(`SELECT count(*) FROM record_claim WHERE source = ? AND external_id = ?`, record.SourceFinna, b.keyOf(bookID).String())
	}
	if records(taru) != 1 || records(hobitti) != 1 {
		t.Fatal("no records kept")
	}
	b.put(fmt.Sprintf("/admin/books/%d/edition", taru), `{"ref":"open-library:/books/OL1M"}`, http.StatusOK)
	b.put(fmt.Sprintf("/admin/books/%d/edition", hobitti), `{"typed":{"title":"The Hobbit"}}`, http.StatusOK)
	if records(taru) != 0 || records(hobitti) != 0 {
		t.Errorf("records left: taru %d, hobitti %d", records(taru), records(hobitti))
	}
	if title := b.shown(hobitti)[kind.FieldTitle]; title != "The Hobbit" {
		t.Errorf("hobitti shows %v", title)
	}
	b.put(fmt.Sprintf("/admin/books/%d/edition", taru), `{"ref":"finna:helmet.1"}`, http.StatusOK)
	if records(taru) != 1 {
		t.Error("the record chosen again was not kept")
	}
}

func TestATitleCorrectedOnAVersionLeavesNoOlderOneOnTheBook(t *testing.T) {
	b := newBooksServer(t)
	castle := b.bookByKafka("Linna")
	b.setEnglishTitle(castle, "The Castel")
	b.work(castle, `{"decision":"separate"}`)
	b.setEnglishTitle(castle, "The Castle")
	for _, id := range []int64{castle, b.workOf(castle)} {
		if got := b.shown(id)[kind.FieldEnglishTitle]; got != "The Castle" {
			t.Errorf("item %d english title = %v", id, got)
		}
	}
}

func TestConfirmingNeverDropsTheFinnaRecord(t *testing.T) {
	b := newBooksServer(t)
	b.knowCatalogues()
	b.importFile(storyGraphFile(storyGraphRow("Taru", "J. R. R. Tolkien", taruISBN, "read")))
	guessed := b.idOf("Taru")
	guessedKey := b.keyOf(guessed)
	if err := b.st.WriteBooks(t.Context(), func(w *store.BookWriter) error {
		return w.PutClaim(t.Context(), record.Identity{Source: record.SourceFinna, ExternalID: guessedKey.String()}, json.RawMessage(taruRecord))
	}); err != nil {
		t.Fatal(err)
	}
	chosen := b.added(`{"ref":"finna:helmet.2"}`)
	records := func(bookID int64) int {
		t.Helper()
		return b.count(`SELECT count(*) FROM record_claim WHERE source = ? AND external_id = ?`, record.SourceFinna, b.keyOf(bookID).String())
	}
	for name, bookID := range map[string]int64{"the suggestion": guessed, "a chosen finna edition": chosen} {
		b.put(fmt.Sprintf("/admin/books/%d/edition", bookID), `{"confirm":"suggested"}`, http.StatusOK)
		if records(bookID) != 1 {
			t.Errorf("confirming %s left %d finna records", name, records(bookID))
		}
	}
	if page := b.edition(chosen); page.Edition.ChosenOn != "finna" {
		t.Errorf("a chosen finna edition confirmed is %+v", page.Edition)
	}
}
