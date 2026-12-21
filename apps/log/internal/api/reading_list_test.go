package api_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/api"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

func (b *booksServer) toRead() []api.WantedBook {
	b.t.Helper()
	code, body := call(b.t, b.srv, "GET", "/public/kinds/book/to-read", "", "")
	if code != http.StatusOK {
		b.t.Fatalf("to-read: %d %s", code, body)
	}
	var list struct {
		Items []api.WantedBook `json:"items"`
	}
	if err := json.Unmarshal([]byte(body), &list); err != nil {
		b.t.Fatal(err)
	}
	return list.Items
}

func (b *booksServer) toReadRaw() string {
	b.t.Helper()
	_, body := call(b.t, b.srv, "GET", "/public/kinds/book/to-read", "", "")
	return body
}

func titlesOf(rows []api.WantedBook) []string {
	titles := []string{}
	for _, row := range rows {
		titles = append(titles, row.Fields["title"].(string))
	}
	return titles
}

func (b *booksServer) toReadCount() int {
	b.t.Helper()
	code, body := call(b.t, b.srv, "GET", "/public/kinds/book", "", "")
	if code != http.StatusOK {
		b.t.Fatalf("book kind: %d %s", code, body)
	}
	var counted struct {
		ToRead int `json:"toRead"`
	}
	if err := json.Unmarshal([]byte(body), &counted); err != nil {
		b.t.Fatal(err)
	}
	return counted.ToRead
}

func TestToReadHoldsTwoWantedVersionsOfOneWorkOnce(t *testing.T) {
	b := newBooksServer(t)
	first := b.typed("Muodonmuutos", "Franz Kafka")
	second := b.versionOf("The Metamorphosis", first)
	b.entry(first, `{"status":"want"}`)
	b.entry(second, `{"status":"want"}`)
	if got := titlesOf(b.toRead()); !reflect.DeepEqual(got, []string{"Muodonmuutos"}) {
		t.Errorf("rows = %v", got)
	}
	if n := b.toReadCount(); n != 1 {
		t.Errorf("toRead = %d", n)
	}
}

func TestToReadPutsTheNewestDecisionFirstThenTheHeading(t *testing.T) {
	b := newBooksServer(t)
	older := b.typed("Zorba", "Nikos Kazantzakis")
	b.entry(older, `{"status":"want"}`)
	b.d.Exec(`UPDATE entry_status SET decided_at = '2026-01-01T00:00:00Z' WHERE item_id = ?`, older)
	sameA := b.typed("Aino", "Juhani Aho")
	sameB := b.typed("Bruno", "Juhani Aho")
	b.entry(sameB, `{"status":"want"}`)
	b.entry(sameA, `{"status":"want"}`)
	b.d.Exec(`UPDATE entry_status SET decided_at = '2026-06-01T00:00:00Z' WHERE item_id IN (?, ?)`, sameA, sameB)
	if got := titlesOf(b.toRead()); !reflect.DeepEqual(got, []string{"Aino", "Bruno", "Zorba"}) {
		t.Errorf("rows = %v", got)
	}
}

func TestToReadLeavesOutAPrivateAndADismissedWantedBook(t *testing.T) {
	b := newBooksServer(t)
	kept := b.typed("Kept", "Franz Kafka")
	private := b.typed("Private", "Franz Kafka")
	dismissed := b.typed("Dismissed", "Franz Kafka")
	for _, id := range []int64{kept, private, dismissed} {
		b.entry(id, `{"status":"want"}`)
	}
	b.entry(private, `{"visibility":"private"}`)
	b.entry(dismissed, `{"dismissal":"dismissed"}`)
	if got := titlesOf(b.toRead()); !reflect.DeepEqual(got, []string{"Kept"}) {
		t.Errorf("rows = %v", got)
	}
}

func TestToReadLosesABookOnceItIsReadingAndTheBookListGainsIt(t *testing.T) {
	b := newBooksServer(t)
	linna := b.typed("Linna", "Franz Kafka")
	b.entry(linna, `{"status":"want"}`)
	if len(b.toRead()) != 1 || b.shownCount("book") != 0 {
		t.Fatalf("wanted: %v, shown %d", titlesOf(b.toRead()), b.shownCount("book"))
	}
	b.entry(linna, `{"status":"reading"}`)
	if got := b.toRead(); len(got) != 0 {
		t.Errorf("rows = %v", titlesOf(got))
	}
	if n := b.shownCount("book"); n != 1 {
		t.Errorf("%d books shown", n)
	}
	if n := b.toReadCount(); n != 0 {
		t.Errorf("toRead = %d", n)
	}
}

func TestToReadNamesThePageOfAWantedVersionsReadWork(t *testing.T) {
	b := newBooksServer(t)
	read := b.typed("Muodonmuutos", "Franz Kafka")
	wanted := b.versionOf("The Metamorphosis", read)
	lonely := b.typed("Rutto", "Albert Camus")
	b.entry(read, `{"status":"read"}`)
	b.entry(wanted, `{"status":"want"}`)
	b.entry(lonely, `{"status":"want"}`)
	work := b.slugOf(b.workOf(read))
	rows := map[string]api.WantedBook{}
	for _, row := range b.toRead() {
		rows[row.Fields["title"].(string)] = row
	}
	known := rows["The Metamorphosis"].Known
	if known == nil || known.Slug != work || known.Kind != kind.Book || known.Title != "Muodonmuutos" {
		t.Errorf("known = %+v", known)
	}
	if rows["Rutto"].Known != nil {
		t.Errorf("a book nobody has read knows %+v", rows["Rutto"].Known)
	}
}

func TestToReadLinksAnAuthorOnlyWhenTheyAreAlreadyPublic(t *testing.T) {
	b := newBooksServer(t)
	b.entry(b.typed("Linna", "Franz Kafka"), `{"status":"read"}`)
	b.entry(b.typed("Rutto", "Albert Camus"), `{"status":"want"}`)
	b.entry(b.typed("Prosessi", "Franz Kafka"), `{"status":"want"}`)
	by := map[string][]api.PublicName{}
	for _, row := range b.toRead() {
		by[row.Fields["title"].(string)] = row.By
	}
	if want := []api.PublicName{{Title: "Albert Camus"}}; !reflect.DeepEqual(by["Rutto"], want) {
		t.Errorf("Rutto by = %+v", by["Rutto"])
	}
	if want := []api.PublicName{{Title: "Franz Kafka", Slug: "franz-kafka"}}; !reflect.DeepEqual(by["Prosessi"], want) {
		t.Errorf("Prosessi by = %+v", by["Prosessi"])
	}
	b.wantNoPage("author", "albert-camus")
}

func TestToReadRowsCarryOnlyTheirTitlesAndYear(t *testing.T) {
	b := newBooksServer(t)
	id := b.added(fmt.Sprintf(`{"typed":{"title":"Muodonmuutos","author":"Franz Kafka","translators":["Pentti Saarikoski"],"publisher":"WSOY","pages":90,"isbn":%q}}`, camusISBN))
	b.entry(id, `{"status":"want"}`)
	body := b.toReadRaw()
	for _, leaked := range []string{"WSOY", "Saarikoski", "publisher", "pages", "translator", "isbn", camusISBN} {
		if strings.Contains(body, leaked) {
			t.Errorf("the reading list leaks %q: %s", leaked, body)
		}
	}
	for _, row := range b.toRead() {
		for field := range row.Fields {
			if !strings.Contains(" title english_title original_title first_published ", " "+field+" ") {
				t.Errorf("field %s on a row", field)
			}
		}
	}
}

func TestToReadIsNotFoundForAKindThatKeepsItsWantsPrivate(t *testing.T) {
	b := newBooksServer(t)
	film, err := b.st.CreateItem(t.Context(), kind.Movie, "Ran", nil)
	if err != nil {
		t.Fatal(err)
	}
	b.entry(film, `{"status":"want"}`)
	for _, name := range []string{kind.Movie, kind.Game, kind.Author, "nothing"} {
		if code, body := call(t, b.srv, "GET", "/public/kinds/"+name+"/to-read", "", ""); code != http.StatusNotFound {
			t.Errorf("%s: %d %s", name, code, body)
		}
	}
	if listed := b.publicList("kind=movie"); len(listed) != 0 {
		t.Errorf("movies listed = %v", slugsOf(listed))
	}
	if _, body := call(t, b.srv, "GET", "/public/kinds/movie", "", ""); strings.Contains(body, "toRead") {
		t.Errorf("movie kind counts a reading list: %s", body)
	}
}

func TestAWantedBookIsInNoPublicAnswerButTheReadingList(t *testing.T) {
	b := newBooksServer(t)
	rutto := b.typed("Rutto", "Albert Camus")
	b.entry(rutto, `{"status":"want","visibility":"public"}`)
	work := b.slugOf(b.workOf(rutto))
	b.wantNoPage("book", work)
	for _, query := range []string{"kind=book", "kind=author", "kind=book&among=tiered", ""} {
		if listed := b.publicList(query); len(listed) != 0 {
			t.Errorf("%q lists %v", query, slugsOf(listed))
		}
	}
	if n := b.shownCount("book"); n != 0 {
		t.Errorf("%d books shown", n)
	}
	_, body := call(t, b.srv, "GET", "/public/presentation", "", "")
	var presentation api.Presentation
	if err := json.Unmarshal([]byte(body), &presentation); err != nil {
		t.Fatal(err)
	}
	if _, named := presentation.Kinds[kind.Book]; named {
		t.Errorf("presentation names the book kind: %s", body)
	}
	if got := titlesOf(b.toRead()); !reflect.DeepEqual(got, []string{"Rutto"}) {
		t.Errorf("rows = %v", got)
	}
}

func TestToReadIsAnEmptyListNotAMissingOne(t *testing.T) {
	b := newBooksServer(t)
	if body := b.toReadRaw(); body != "{\"items\":[]}\n" && body != "{\"items\":[]}" {
		t.Errorf("empty list = %q", body)
	}
}
