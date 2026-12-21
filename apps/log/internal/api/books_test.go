package api_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/api"
	"github.com/pennane/pennanen.dev/apps/log/internal/platform/db"
	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/rule"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/books"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/finna"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/openlibrary"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/syncs"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/take"
	"github.com/pennane/pennanen.dev/apps/log/internal/world"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

func TestAWorkIsNoKindOfItsOwnToAnyone(t *testing.T) {
	srv, d := newServerWithDB(t)
	st := store.Open(d)
	if _, err := knowItem(t.Context(), st, record.Identity{Source: record.SourceBookWork, ExternalID: "w1"}, reading.BookWork{Title: "Hidden Work"}); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"/admin/kinds", "/admin/settings", "/public/presentation"} {
		code, body := call(t, srv, "GET", path, token, "")
		if code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, code, body)
		}
		if strings.Contains(body, `"work"`) {
			t.Errorf("%s names the work kind", path)
		}
		if !strings.Contains(body, `"book"`) || !strings.Contains(body, `"author"`) {
			t.Errorf("%s lacks books or authors", path)
		}
	}
	for path, want := range map[string]int{
		"/public/kinds/work":             http.StatusNotFound,
		"/public/items/work/hidden-work": http.StatusNotFound,
	} {
		if code, body := call(t, srv, "GET", path, "", ""); code != want {
			t.Errorf("%s: %d %s, want %d", path, code, body, want)
		}
	}
	for _, path := range []string{"/public/items?limit=100", "/public/items?kind=work&limit=100", "/admin/items", "/admin/entries?kind=work"} {
		if code, body := call(t, srv, "GET", path, token, ""); code != http.StatusOK || strings.TrimSpace(body) != "[]" {
			t.Errorf("%s: %d %s, want nothing", path, code, body)
		}
	}
	if code, body := call(t, srv, "PUT", "/admin/settings/kinds/work", token, `{"title":"works"}`); code != http.StatusNotFound {
		t.Errorf("settings of works: %d %s", code, body)
	}
	if slices.ContainsFunc(kind.Listed(), func(k kind.Kind) bool { return k.Name == kind.Work }) {
		t.Error("works are a listed kind")
	}
}

type rulePasses struct {
	run    int
	broken error
}

func (p *rulePasses) of(proposer rule.Proposer) rule.Proposer {
	propose := proposer.Propose
	proposer.Propose = func(ctx context.Context, q record.Queryer) ([]rule.Proposal, error) {
		p.run++
		if p.broken != nil {
			return nil, p.broken
		}
		return propose(ctx, q)
	}
	return proposer
}

type booksServer struct {
	t           *testing.T
	d           *sql.DB
	srv         *httptest.Server
	st          *store.Store
	authors     *rulePasses
	shelves     *rulePasses
	finna       *fakeFinna
	openLibrary *fakeOpenLibrary
}

func newBooksServer(t *testing.T) *booksServer {
	t.Helper()
	d, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "log.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if err := take.WriteKindStatuses(t.Context(), d, kind.All()); err != nil {
		t.Fatal(err)
	}
	b := &booksServer{t: t, d: d, authors: &rulePasses{}, shelves: &rulePasses{}}
	records := record.New(d, reading.ReadRecord, reading.ReadersVersion)
	b.st = store.New(d, records, world.New(d, records), []rule.Proposer{b.shelves.of(books.ShelfProposer), b.authors.of(books.AuthorProposer)})
	b.finna, b.openLibrary = &fakeFinna{}, &fakeOpenLibrary{}
	b.serve()
	return b
}

func (b *booksServer) serve(running ...*syncs.Sync) {
	b.t.Helper()
	if b.srv != nil {
		b.srv.Close()
	}
	finnaServer, openLibraryServer := httptest.NewServer(b.finna), httptest.NewServer(b.openLibrary)
	b.t.Cleanup(finnaServer.Close)
	b.t.Cleanup(openLibraryServer.Close)
	finnaClient, openLibraryClient := finna.NewClient(), openlibrary.NewClient()
	finnaClient.BaseURL, openLibraryClient.BaseURL = finnaServer.URL, openLibraryServer.URL
	b.srv = httptest.NewServer((&api.Server{Store: b.st, AdminToken: token, Syncs: running, Finna: finnaClient, OpenLibrary: openLibraryClient}).Handler())
	b.t.Cleanup(b.srv.Close)
}

func (b *booksServer) item(kindName, title string) int64 {
	b.t.Helper()
	id, err := b.st.CreateItem(b.t.Context(), kindName, title, nil)
	if err != nil {
		b.t.Fatal(err)
	}
	return id
}

func (b *booksServer) bookByKafka(title string) int64 {
	b.t.Helper()
	id := b.item(kind.Book, title)
	if err := b.st.SetCredits(b.t.Context(), id, reading.BookCredits{Main: "Franz Kafka", SettledBy: reading.SettledByAP}); err != nil {
		b.t.Fatal(err)
	}
	return id
}

func (b *booksServer) send(method, path, body string) {
	b.t.Helper()
	if code, answer := call(b.t, b.srv, method, path, token, body); code >= http.StatusBadRequest {
		b.t.Fatalf("%s %s %s: %d %s", method, path, body, code, answer)
	}
}

func (b *booksServer) wantStatus(name, want string) {
	b.t.Helper()
	var got string
	err := b.d.QueryRow(`
		SELECT st.status FROM entry_status st JOIN item i ON i.id = st.item_id WHERE i.slug = ?`, name).Scan(&got)
	if err != nil || got != want {
		b.t.Errorf("%s is %q (%v), want %s", name, got, err, want)
	}
}

func TestAnAuthorFollowsAStatusApSetsOnABook(t *testing.T) {
	b := newBooksServer(t)
	castle, trial := b.bookByKafka("Linna"), b.bookByKafka("Oikeusjuttu")
	entry := func(id int64) string { return fmt.Sprintf("/admin/items/%d/entry", id) }

	b.send("PATCH", entry(castle), `{"status":"want"}`)
	b.wantStatus("franz-kafka", kind.Want)
	b.send("PATCH", entry(castle), `{"status":"reading"}`)
	b.wantStatus("franz-kafka", kind.Reading)
	b.send("POST", "/admin/entries/change", fmt.Sprintf(`{"itemIds":[%d,%d],"change":{"status":"read"}}`, castle, trial))
	b.wantStatus("franz-kafka", kind.Read)
	b.send("PATCH", entry(castle), `{"status":"want"}`)
	b.send("POST", "/admin/entries/change", fmt.Sprintf(`{"itemIds":[%d],"change":{"dismissal":"dismissed"}}`, trial))
	b.wantStatus("franz-kafka", kind.Want)
	b.send("PATCH", entry(trial), `{"dismissal":"kept"}`)
	b.wantStatus("franz-kafka", kind.Read)
	if b.shelves.run != 0 {
		t.Errorf("the shelf rule ran %d times", b.shelves.run)
	}
}

func TestOnlyABooksStatusOrDismissalRunsTheAuthorRule(t *testing.T) {
	b := newBooksServer(t)
	game, castle := b.item(kind.Game, "Hades"), b.bookByKafka("Linna")
	b.send("PATCH", fmt.Sprintf("/admin/items/%d/entry", game), `{"status":"played"}`)
	b.send("POST", "/admin/entries/change", fmt.Sprintf(`{"itemIds":[%d],"change":{"dismissal":"dismissed"}}`, game))
	b.send("PATCH", fmt.Sprintf("/admin/items/%d/entry", castle), `{"prose":"Snow."}`)
	if b.authors.run != 0 {
		t.Errorf("the author rule ran %d times", b.authors.run)
	}
	b.send("POST", "/admin/entries/change", fmt.Sprintf(`{"itemIds":[%d,%d],"change":{"dismissal":"kept"}}`, game, castle))
	if b.authors.run == 0 {
		t.Error("the author rule did not run for a book changed beside a game")
	}
}

func TestAFailedAuthorRuleDoesNotFailTheSavedChange(t *testing.T) {
	b := newBooksServer(t)
	castle := b.bookByKafka("Linna")
	b.authors.broken = errors.New("the rules stopped")
	b.send("PATCH", fmt.Sprintf("/admin/items/%d/entry", castle), `{"status":"read"}`)
	b.wantStatus("linna", kind.Read)
	b.send("POST", "/admin/entries/change", fmt.Sprintf(`{"itemIds":[%d],"change":{"status":"dropped"}}`, castle))
	b.wantStatus("linna", kind.Dropped)
	if b.authors.run != 2 {
		t.Errorf("the author rule ran %d times, want 2", b.authors.run)
	}
}

const (
	taruISBN   = "9789510271841"
	lordISBN   = "9780140283297"
	taruRecord = `{"id":"helmet.1","title":"Taru sormusten herrasta","year":"2002","publishers":["WSOY"],"isbns":["978-951-0-27184-1 (sid.)"],` +
		`"physicalDescriptions":["1197 sivua"],"nonPresenterAuthors":[{"name":"Tolkien, J. R. R.","role":"kirjoittaja"},{"name":"Juva, Kersti","role":"kääntäjä"}],` +
		`"languages":["fin"],"formats":[{"value":"1/Book/Book/"}]}`
	hobittiRecord = `{"id":"helmet.2","title":"Hobitti","year":"2003","publishers":["WSOY"],` +
		`"nonPresenterAuthors":[{"name":"Tolkien, J. R. R.","role":"kirjoittaja"},{"name":"Salo, Kersti","role":"kääntäjä"}],"languages":["fin"]}`
	writerlessRecord = `{"id":"helmet.3","title":"Kalevala","year":"1999","nonPresenterAuthors":[{"name":"Lönnrot, Elias","role":"toimittaja"}]}`
	omensRecord      = `{"id":"helmet.4","title":"Hyvät enteet","nonPresenterAuthors":[{"name":"Pratchett, Terry","role":"kirjoittaja"},` +
		`{"name":"Gaiman, Neil","role":"kirjoittaja"},{"name":"Kapari, Jukka","role":"kääntäjä"},{"name":"Lukija, Lauri","role":"lukija"}]}`
	lordWork = `{"author_name":["J. R. R. Tolkien"],"first_publish_year":1954,"key":"/works/OL27448W","title":"The Lord of the Rings",` +
		`"editions":{"docs":[{"key":"/books/OL1M","title":"The Lord of the Rings","publisher":["HarperCollins"],"publish_date":["2005"],"isbn":["9780140283297"],"language":["eng"],"format":["Paperback"]}]}}`
	taruWork = `{"author_name":["J. R. R. Tolkien","Kersti Juva"],"key":"/works/OL2W","title":"Taru sormusten herrasta",` +
		`"editions":{"docs":[{"key":"/books/OL2M","title":"Taru sormusten herrasta","isbn":["9510271845"]}]}}`
)

type fakeFinna struct {
	mu      sync.Mutex
	records []string
	down    bool
	during  func()
	asked   []string
}

func (f *fakeFinna) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if f.during != nil {
		f.during()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, r.URL.Path+" "+r.URL.Query().Get("id")+r.URL.Query().Get("lookfor"))
	if f.down {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	kept := []string{}
	for _, found := range f.records {
		var fields struct{ ID, Title string }
		json.Unmarshal([]byte(found), &fields)
		if r.URL.Path == "/v1/record" && fields.ID == r.URL.Query().Get("id") ||
			r.URL.Path == "/v1/search" && strings.Contains(strings.ToLower(fields.Title), strings.ToLower(r.URL.Query().Get("lookfor"))) {
			kept = append(kept, found)
		}
	}
	fmt.Fprintf(w, `{"status":"OK","records":[%s]}`, strings.Join(kept, ","))
}

func (f *fakeFinna) times() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.asked)
}

type fakeOpenLibrary struct {
	mu     sync.Mutex
	works  []string
	down   bool
	during func()
	asked  []string
}

func (f *fakeOpenLibrary) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if f.during != nil {
		f.during()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	q := r.URL.Query().Get("q")
	f.asked = append(f.asked, q)
	if f.down {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	kept := []string{}
	for _, work := range f.works {
		edition, byKey := strings.CutPrefix(q, "edition_key:")
		if byKey && strings.Contains(work, `"/books/`+edition+`"`) || !byKey && strings.Contains(strings.ToLower(work), strings.ToLower(q)) {
			kept = append(kept, work)
		}
	}
	fmt.Fprintf(w, `{"docs":[%s]}`, strings.Join(kept, ","))
}

func (b *booksServer) knowCatalogues() {
	b.finna.records = []string{taruRecord, hobittiRecord, writerlessRecord, omensRecord}
	b.openLibrary.works = []string{lordWork, taruWork}
}

func (b *booksServer) add(body string) (int, int64) {
	b.t.Helper()
	code, answer := call(b.t, b.srv, "POST", "/admin/items/from-book", token, body)
	if code != http.StatusCreated && code != http.StatusOK {
		b.t.Fatalf("add %s: %d %s", body, code, answer)
	}
	var added struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(answer), &added); err != nil || added.ID == 0 {
		b.t.Fatalf("add %s: %s (%v)", body, answer, err)
	}
	return code, added.ID
}

func (b *booksServer) added(body string) int64 {
	b.t.Helper()
	code, id := b.add(body)
	if code != http.StatusCreated {
		b.t.Fatalf("add %s: %d, want 201", body, code)
	}
	return id
}

type editionOf struct {
	Title       string   `json:"title"`
	Translators []string `json:"translators"`
	Publisher   string   `json:"publisher"`
	Year        string   `json:"year"`
	Pages       int      `json:"pages"`
	ISBN        string   `json:"isbn"`
	Format      string   `json:"format"`
	Language    string   `json:"language"`
	ChosenOn    string   `json:"chosenOn"`
}

type bookNamed struct {
	BookID int64  `json:"bookId"`
	Title  string `json:"title"`
}

type editionPage struct {
	Standing  string     `json:"standing"`
	Edition   editionOf  `json:"edition"`
	Suggested *editionOf `json:"suggested"`
	WorkID    int64      `json:"workId"`
	Versions  []struct {
		BookID   int64  `json:"bookId"`
		Title    string `json:"title"`
		Format   string `json:"format"`
		Language string `json:"language"`
		Version  string `json:"version"`
	} `json:"versions"`
	Contents []struct {
		WorkID int64  `json:"workId"`
		Title  string `json:"title"`
		BookID int64  `json:"bookId"`
	} `json:"contents"`
	ReadIn *bookNamed  `json:"readIn"`
	AlsoIn []bookNamed `json:"alsoIn"`
}

func (b *booksServer) edition(bookID int64) editionPage {
	b.t.Helper()
	var page editionPage
	if err := json.Unmarshal([]byte(b.get(fmt.Sprintf("/admin/books/%d/edition", bookID))), &page); err != nil {
		b.t.Fatal(err)
	}
	return page
}

func (b *booksServer) shown(itemID int64) map[string]any {
	b.t.Helper()
	view, err := b.st.GetItem(b.t.Context(), itemID)
	if err != nil {
		b.t.Fatal(err)
	}
	return view.Verdicts.Values
}

func (b *booksServer) put(path, body string, want int) string {
	b.t.Helper()
	code, answer := call(b.t, b.srv, "PUT", path, token, body)
	if code != want {
		b.t.Fatalf("PUT %s %s: %d %s, want %d", path, body, code, answer, want)
	}
	return answer
}

func (b *booksServer) count(query string, args ...any) int {
	b.t.Helper()
	var n int
	if err := b.d.QueryRow(query, args...).Scan(&n); err != nil {
		b.t.Fatal(err)
	}
	return n
}

func TestAddingFromFinnaGivesAChosenEditionWithItsWriterAndTranslator(t *testing.T) {
	b := newBooksServer(t)
	b.knowCatalogues()
	taru := b.added(`{"ref":"finna:helmet.1"}`)

	page := b.edition(taru)
	want := editionOf{Title: "Taru sormusten herrasta", Translators: []string{"Kersti Juva"}, Publisher: "WSOY", Year: "2002", Pages: 1197, ISBN: taruISBN, Format: "print", Language: "fin", ChosenOn: "finna"}
	if page.Standing != "chosen" || !reflect.DeepEqual(page.Edition, want) || page.Suggested != nil {
		t.Errorf("edition = %+v, want chosen %+v", page, want)
	}
	if authors := b.shown(taru)["authors"]; !reflect.DeepEqual(authors, []string{"J. R. R. Tolkien"}) {
		t.Errorf("authors = %v", authors)
	}
	if b.authors.run == 0 {
		t.Error("the author rule did not run")
	}
	if !slices.Contains(b.finna.asked, "/v1/record helmet.1") {
		t.Errorf("finna was asked %v, want the record fetched again", b.finna.asked)
	}
	if len(page.Versions) != 1 || page.Versions[0].BookID != taru || page.Versions[0].Version != "main" || page.WorkID == 0 {
		t.Errorf("versions = %+v", page.Versions)
	}
	omens := b.added(`{"ref":"finna:helmet.4"}`)
	if authors := b.shown(omens)["authors"]; !reflect.DeepEqual(authors, []string{"Terry Pratchett", "Neil Gaiman"}) {
		t.Errorf("authors of two writers = %v", authors)
	}
	if credits, err := b.st.CreditsOfTheWork(t.Context(), omens); err != nil || len(credits) != 1 || credits[0].Main != "Terry Pratchett" || credits[0].SettledBy != reading.SettledByAP {
		t.Errorf("credits = %+v (%v)", credits, err)
	}
}

func TestAddingFromOpenLibraryTakesItsAuthorOnlyWhenItListsOne(t *testing.T) {
	b := newBooksServer(t)
	b.knowCatalogues()
	lord := b.added(`{"ref":"open-library:/books/OL1M"}`)
	if authors := b.shown(lord)["authors"]; !reflect.DeepEqual(authors, []string{"J. R. R. Tolkien"}) {
		t.Errorf("authors of one = %v", authors)
	}
	b.wantUnchangedBy("an edition of several authors", func() {
		if code, body := call(t, b.srv, "POST", "/admin/items/from-book", token, `{"ref":"open-library:/books/OL2M"}`); code != http.StatusUnprocessableEntity {
			t.Errorf("several authors: %d %s", code, body)
		}
	})
	taru := b.added(`{"ref":"open-library:/books/OL2M","author":"J. R. R. Tolkien"}`)
	if authors := b.shown(taru)["authors"]; !reflect.DeepEqual(authors, []string{"J. R. R. Tolkien"}) {
		t.Errorf("authors typed = %v", authors)
	}
	if page := b.edition(taru); page.Edition.ChosenOn != "open-library" || page.Edition.ISBN != "9510271845" {
		t.Errorf("edition = %+v", page.Edition)
	}
}

func TestARecordWithoutAWriterNeedsATypedAuthor(t *testing.T) {
	b := newBooksServer(t)
	b.knowCatalogues()
	if code, body := call(t, b.srv, "POST", "/admin/items/from-book", token, `{"ref":"finna:helmet.3"}`); code != http.StatusUnprocessableEntity {
		t.Fatalf("no writer: %d %s", code, body)
	}
	kalevala := b.added(`{"ref":"finna:helmet.3","author":"Elias Lönnrot"}`)
	if authors := b.shown(kalevala)["authors"]; !reflect.DeepEqual(authors, []string{"Elias Lönnrot"}) {
		t.Errorf("authors = %v", authors)
	}
}

func TestARefThatNoLongerResolvesIsRefused(t *testing.T) {
	b := newBooksServer(t)
	b.knowCatalogues()
	for _, ref := range []string{"finna:gone", "open-library:/books/OL404M", "goodreads:1", "finna:"} {
		if code, body := call(t, b.srv, "POST", "/admin/items/from-book", token, `{"ref":"`+ref+`"}`); code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", ref, code, body)
		}
	}
	b.finna.down = true
	if code, body := call(t, b.srv, "POST", "/admin/items/from-book", token, `{"ref":"finna:helmet.1"}`); code != http.StatusBadGateway {
		t.Errorf("finna down: %d %s", code, body)
	}
	if n := b.count(`SELECT count(*) FROM item WHERE kind = ?`, kind.Book); n != 0 {
		t.Errorf("%d books", n)
	}
}

func TestAddingABookAlreadyHeldByISBNReturnsIt(t *testing.T) {
	b := newBooksServer(t)
	b.knowCatalogues()
	b.importFile(storyGraphFile(storyGraphRow("Sormusten herra", "J.R.R. Tolkien", taruISBN, "read")))
	held := b.idOf("Sormusten herra")
	b.wantUnchangedBy("adding it again", func() {
		if code, id := b.add(`{"ref":"finna:helmet.1"}`); code != http.StatusOK || id != held {
			t.Errorf("added %d %d, want 200 with %d", code, id, held)
		}
		if code, id := b.add(`{"ref":"open-library:/books/OL2M"}`); code != http.StatusOK || id != held {
			t.Errorf("by its ten-digit isbn: %d %d, want 200 with %d", code, id, held)
		}
	})
}

type bookSearch struct {
	Results []struct {
		Ref         string   `json:"ref"`
		Title       string   `json:"title"`
		Authors     []string `json:"authors"`
		Year        string   `json:"year"`
		Publisher   string   `json:"publisher"`
		Translators []string `json:"translators"`
		ISBN        string   `json:"isbn"`
		ItemID      int64    `json:"itemId"`
	} `json:"results"`
	Problems []string `json:"problems"`
}

func (b *booksServer) search(q string) bookSearch {
	b.t.Helper()
	var found bookSearch
	if err := json.Unmarshal([]byte(b.get("/admin/books/search?q="+q)), &found); err != nil || found.Results == nil || found.Problems == nil {
		b.t.Fatalf("search %s: %+v (%v)", q, found, err)
	}
	return found
}

func TestSearchAsksFinnaFirstAndListsAnISBNOnce(t *testing.T) {
	b := newBooksServer(t)
	b.knowCatalogues()
	b.importFile(storyGraphFile(storyGraphRow("Hobitti", "J. R. R. Tolkien", "", "read")))
	hobitti := b.idOf("Hobitti")

	found := b.search("taru")
	if len(found.Results) != 1 || found.Results[0].Ref != "finna:helmet.1" || !reflect.DeepEqual(found.Results[0].Authors, []string{"J. R. R. Tolkien"}) ||
		!reflect.DeepEqual(found.Results[0].Translators, []string{"Kersti Juva"}) || found.Results[0].Year != "2002" || found.Results[0].Publisher != "WSOY" || found.Results[0].ItemID != 0 {
		t.Errorf("taru = %+v", found)
	}
	if found := b.search("lord"); len(found.Results) != 1 || found.Results[0].Ref != "open-library:/books/OL1M" || found.Results[0].Year != "2005" {
		t.Errorf("lord = %+v", found)
	}
	if found := b.search("hobitti"); len(found.Results) != 1 || found.Results[0].ItemID != hobitti {
		t.Errorf("a book in the log without an isbn is known by its title and author: %+v", found)
	}
	taru := b.added(`{"ref":"finna:helmet.1"}`)
	if found := b.search("taru"); found.Results[0].ItemID != taru {
		t.Errorf("after adding: %+v", found)
	}
}

func TestOneCatalogueDownStillGivesTheOthersResults(t *testing.T) {
	b := newBooksServer(t)
	b.knowCatalogues()
	b.finna.down = true
	found := b.search("taru")
	if len(found.Results) != 1 || found.Results[0].Ref != "open-library:/books/OL2M" || len(found.Problems) != 1 || !strings.HasPrefix(found.Problems[0], "Finna had no answer for taru") {
		t.Errorf("finna down = %+v", found)
	}
	b.finna.down, b.openLibrary.down = false, true
	found = b.search("taru")
	if len(found.Results) != 1 || found.Results[0].Ref != "finna:helmet.1" || len(found.Problems) != 1 || !strings.HasPrefix(found.Problems[0], "Open Library had no answer for taru") {
		t.Errorf("open library down = %+v", found)
	}
}

func TestTypingABookNeedsATitleAndAnAuthor(t *testing.T) {
	b := newBooksServer(t)
	for _, body := range []string{
		`{"typed":{"title":"Linna"}}`, `{"typed":{"author":"Franz Kafka"}}`, `{"typed":{"title":" ","author":"Franz Kafka"}}`,
		`{"typed":{"title":"Linna","author":"!!"}}`, `{}`, `{"ref":"finna:helmet.1","typed":{"title":"Linna","author":"Franz Kafka"}}`,
		`{"typed":{"title":"Linna","author":"Franz Kafka","format":"scroll"}}`, `{"typed":{"title":"Linna","author":"Franz Kafka","isbn":"123"}}`,
		`{"typed":{"title":"Linna","author":"Franz Kafka","year":"last spring"}}`,
	} {
		if code, answer := call(t, b.srv, "POST", "/admin/items/from-book", token, body); code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", body, code, answer)
		}
	}
	if n := b.count(`SELECT count(*) FROM item`); n != 0 {
		t.Errorf("%d items", n)
	}
}

func TestATypedBookIsPrintUnlessSaidAndATheatreEntryNeedsNoISBN(t *testing.T) {
	b := newBooksServer(t)
	linna := b.added(`{"typed":{"title":"Linna","author":"Franz Kafka","translators":["Kristiina Kivivuori"]}}`)
	stage := b.added(`{"typed":{"title":"Muodonmuutos","author":"Franz Kafka","format":"theatre","year":"2019"}}`)
	if page := b.edition(linna); page.Standing != "chosen" || page.Edition.Format != "print" || page.Edition.ChosenOn != "typed" || !reflect.DeepEqual(page.Edition.Translators, []string{"Kristiina Kivivuori"}) {
		t.Errorf("linna = %+v", page)
	}
	if page := b.edition(stage); page.Edition.Format != "theatre" || page.Edition.ISBN != "" || page.Edition.Year != "2019" {
		t.Errorf("theatre = %+v", page)
	}
	if _, again := b.add(`{"typed":{"title":"Muodonmuutos","author":"Franz Kafka","format":"theatre"}}`); again == stage {
		t.Error("a theatre entry was taken for another by its title")
	}
	if code, again := b.add(`{"typed":{"title":"Linna","author":"Franz Kafka"}}`); code != http.StatusOK || again != linna {
		t.Errorf("the same typed book: %d %d, want %d", code, again, linna)
	}
}

func TestConfirmingKeepsTheRowsOwnEditionOrTakesTheSuggestion(t *testing.T) {
	b := newBooksServer(t)
	b.importFile(storyGraphFile(storyGraphRow("Linna", "Franz Kafka", kafkaISBN, "read"), storyGraphRow("Taru", "J. R. R. Tolkien", taruISBN, "read")))
	linna, taru := b.idOf("Linna"), b.idOf("Taru")
	taruKey := b.keyOf(taru)
	if err := b.st.WriteBooks(t.Context(), func(w *store.BookWriter) error {
		return w.PutClaim(t.Context(), record.Identity{Source: record.SourceFinna, ExternalID: taruKey.String()}, json.RawMessage(taruRecord))
	}); err != nil {
		t.Fatal(err)
	}

	page := b.edition(linna)
	if page.Standing != "guessed" || page.Edition.Title != "Linna" || page.Edition.ISBN != kafkaISBN || page.Edition.Format != "print" || page.Suggested != nil {
		t.Errorf("guessed = %+v", page)
	}
	b.put(fmt.Sprintf("/admin/books/%d/edition", linna), `{"confirm":"suggested"}`, http.StatusOK)
	page = b.edition(linna)
	if page.Standing != "chosen" || page.Edition.Title != "Linna" || page.Edition.ISBN != kafkaISBN || page.Edition.Format != "print" || page.Edition.ChosenOn != "confirmed" {
		t.Errorf("confirmed = %+v", page)
	}

	if page := b.edition(taru); page.Standing != "guessed" || page.Suggested == nil || page.Suggested.Publisher != "WSOY" || page.Suggested.Title != "Taru sormusten herrasta" {
		t.Errorf("suggested = %+v", page)
	}
	b.put(fmt.Sprintf("/admin/books/%d/edition", taru), `{"confirm":"suggested"}`, http.StatusOK)
	if page := b.edition(taru); page.Standing != "chosen" || page.Edition.Publisher != "WSOY" || page.Edition.ChosenOn != "finna" || b.shown(taru)[kind.FieldTitle] != "Taru sormusten herrasta" {
		t.Errorf("taken = %+v", page)
	}
}

func TestAnEditionIsChosenFromACatalogueOrTyped(t *testing.T) {
	b := newBooksServer(t)
	b.knowCatalogues()
	b.importFile(storyGraphFile(storyGraphRow("Taru", "J. R. R. Tolkien", "", "read")))
	taru := b.idOf("Taru")
	b.put(fmt.Sprintf("/admin/books/%d/edition", taru), `{"ref":"open-library:/books/OL1M"}`, http.StatusOK)
	if page := b.edition(taru); page.Edition.ISBN != lordISBN || page.Edition.Format != "print" || page.Edition.ChosenOn != "open-library" {
		t.Errorf("from open library = %+v", page.Edition)
	}
	b.put(fmt.Sprintf("/admin/books/%d/edition", taru), `{"typed":{"title":"Sormusten herra","format":"audio","pages":3}}`, http.StatusOK)
	if page := b.edition(taru); page.Edition.Title != "Sormusten herra" || page.Edition.Format != "audio" || page.Edition.ISBN != "" || page.Edition.ChosenOn != "typed" {
		t.Errorf("typed = %+v", page.Edition)
	}
	if code, body := call(t, b.srv, "PUT", fmt.Sprintf("/admin/books/%d/edition", taru), token, `{"typed":{"title":"X","author":"Y"}}`); code != http.StatusBadRequest {
		t.Errorf("an author in an edition: %d %s", code, body)
	}
}

func TestOnlyABookHasAnEdition(t *testing.T) {
	b := newBooksServer(t)
	b.knowCatalogues()
	game := b.item(kind.Game, "Hades")
	for _, body := range []string{`{"confirm":"suggested"}`, `{"typed":{"title":"Hades"}}`, `{"ref":"finna:helmet.1"}`, `{}`, `{"confirm":"everything"}`} {
		b.put(fmt.Sprintf("/admin/books/%d/edition", game), body, http.StatusUnprocessableEntity)
	}
	if code, _ := call(t, b.srv, "GET", fmt.Sprintf("/admin/books/%d/edition", game), token, ""); code != http.StatusUnprocessableEntity {
		t.Errorf("reading a game's edition: %d", code)
	}
	if code, _ := call(t, b.srv, "GET", "/admin/books/9999/edition", token, ""); code != http.StatusNotFound {
		t.Errorf("a missing book: %d", code)
	}
	if slices.Contains(b.finna.asked, "/v1/record helmet.1") {
		t.Error("finna was asked for a game")
	}
}

func (b *booksServer) setEnglishTitle(itemID int64, title string) {
	b.t.Helper()
	if code, body := call(b.t, b.srv, "PATCH", fmt.Sprintf("/admin/items/%d/fields", itemID), token, `{"english_title":"`+title+`"}`); code != http.StatusOK {
		b.t.Fatalf("english title: %d %s", code, body)
	}
}

func TestAddingWithSameWorkAsGivesAnotherVersionSharingTitlesAndAuthor(t *testing.T) {
	b := newBooksServer(t)
	b.knowCatalogues()
	taru := b.added(`{"ref":"finna:helmet.1"}`)
	b.setEnglishTitle(taru, "The Lord of the Rings")
	lord := b.added(fmt.Sprintf(`{"ref":"open-library:/books/OL1M","sameWorkAs":%d}`, taru))
	if lord == taru {
		t.Fatal("no second entry")
	}
	for _, id := range []int64{taru, lord} {
		shown := b.shown(id)
		if shown[kind.FieldEnglishTitle] != "The Lord of the Rings" || !reflect.DeepEqual(shown["authors"], []string{"J. R. R. Tolkien"}) {
			t.Errorf("book %d shows %v", id, shown)
		}
	}
	page := b.edition(lord)
	if len(page.Versions) != 2 || page.Versions[0].BookID != taru || page.Versions[0].Version != "main" || page.Versions[1].Version != "other" ||
		page.Versions[1].Format != "print" || page.Versions[1].Language != "eng" {
		t.Errorf("versions = %+v", page.Versions)
	}
	if code, body := call(t, b.srv, "POST", "/admin/items/from-book", token, `{"typed":{"title":"X","author":"Y"},"sameWorkAs":99999}`); code != http.StatusNotFound {
		t.Errorf("the same work as nothing: %d %s", code, body)
	}
}

func TestCorrectingAnEnglishTitleOnOneVersionShowsOnAll(t *testing.T) {
	b := newBooksServer(t)
	b.knowCatalogues()
	taru := b.added(`{"ref":"finna:helmet.1"}`)
	lord := b.added(fmt.Sprintf(`{"typed":{"title":"The Lord of the Rings","author":"J. R. R. Tolkien"},"sameWorkAs":%d}`, taru))
	b.setEnglishTitle(lord, "The Lord of the Rings")
	b.setEnglishTitle(taru, "Lord of the Rings")
	for _, id := range []int64{taru, lord, b.edition(taru).WorkID} {
		if got := b.shown(id)[kind.FieldEnglishTitle]; got != "Lord of the Rings" {
			t.Errorf("item %d english title = %v", id, got)
		}
	}
}

func (b *booksServer) work(bookID int64, body string) []string {
	b.t.Helper()
	var answer struct {
		Problems []string `json:"problems"`
	}
	if err := json.Unmarshal([]byte(b.put(fmt.Sprintf("/admin/books/%d/work", bookID), body, http.StatusOK)), &answer); err != nil || answer.Problems == nil {
		b.t.Fatalf("work: %+v (%v)", answer, err)
	}
	return answer.Problems
}

func TestSeparateGivesANewWorkThatWikidataLeavesAlone(t *testing.T) {
	b := newBooksServer(t)
	b.knowCatalogues()
	taru := b.added(`{"ref":"finna:helmet.1"}`)
	b.setEnglishTitle(taru, "The Lord of the Rings")
	hobitti := b.added(fmt.Sprintf(`{"ref":"finna:helmet.2","sameWorkAs":%d}`, taru))
	before := b.workOf(hobitti)

	if problems := b.work(hobitti, `{"decision":"separate"}`); len(problems) != 0 {
		t.Errorf("problems = %v", problems)
	}
	separated := b.workOf(hobitti)
	if separated == before {
		t.Fatal("still the same work")
	}
	shown := b.shown(hobitti)
	if _, titled := shown[kind.FieldEnglishTitle]; titled || !reflect.DeepEqual(shown["authors"], []string{"J. R. R. Tolkien"}) {
		t.Errorf("hobitti shows %v", shown)
	}
	if b.shown(taru)[kind.FieldEnglishTitle] != "The Lord of the Rings" || b.workOf(taru) != before {
		t.Error("taru moved or lost its title")
	}
	if err := b.st.WriteBooks(t.Context(), func(w *store.BookWriter) error {
		result, err := w.MatchWhileOpen(t.Context(), separated, record.Identity{Source: record.SourceWikidata, ExternalID: "Q74287"}, reading.WikidataWork{EnglishTitle: "The Hobbit"})
		if err == nil && result.Outcome != store.MatchNotOpen {
			t.Errorf("matched: %+v", result)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestSameWorkAsJoinsEveryVersionAndTellsWhatOfApsGaveWay(t *testing.T) {
	b := newBooksServer(t)
	b.knowCatalogues()
	taru := b.added(`{"ref":"finna:helmet.1"}`)
	b.setEnglishTitle(taru, "The Lord of the Rings")
	lord := b.added(`{"typed":{"title":"The Lord of the Rings","author":"John Tolkien"}}`)
	audio := b.added(fmt.Sprintf(`{"typed":{"title":"The Lord of the Rings","author":"John Tolkien","format":"audio"},"sameWorkAs":%d}`, lord))
	b.setEnglishTitle(lord, "Lord of the Rings")
	old := b.workOf(lord)

	problems := b.work(lord, fmt.Sprintf(`{"decision":"same-work-as","bookId":%d}`, taru))
	for _, id := range []int64{taru, lord, audio} {
		shown := b.shown(id)
		if b.workOf(id) != b.workOf(taru) || shown[kind.FieldEnglishTitle] != "The Lord of the Rings" || !reflect.DeepEqual(shown["authors"], []string{"J. R. R. Tolkien"}) {
			t.Errorf("book %d: work %d, shows %v", id, b.workOf(id), shown)
		}
	}
	wantProblems := []string{
		"The Lord of the Rings: its english title Lord of the Rings, chosen in the log, gave way to The Lord of the Rings, since the two books are one work",
		"The Lord of the Rings: its authors, John Tolkien, chosen in the log, gave way to J. R. R. Tolkien, since it is the same work as Taru sormusten herrasta",
	}
	for _, want := range wantProblems {
		if !slices.Contains(problems, want) {
			t.Errorf("problems = %q, want %q", problems, want)
		}
	}
	if versions, err := b.st.VersionsOf(t.Context(), old); err != nil || len(versions) != 0 {
		t.Errorf("the old work still has %v (%v)", versions, err)
	}
	if works := b.unchecked(); slices.ContainsFunc(works, func(w uncheckedWork) bool { return w.WorkID == old }) {
		t.Errorf("the old work shows: %+v", works)
	}
}

func TestSameWorkAsLetsTheMainVersionsTitleWinBetweenApsTwo(t *testing.T) {
	b := newBooksServer(t)
	taru := b.added(`{"typed":{"title":"Taru sormusten herrasta","author":"J. R. R. Tolkien"}}`)
	lord := b.added(`{"typed":{"title":"The Lord of the Rings","author":"J. R. R. Tolkien"}}`)
	b.setEnglishTitle(taru, "Lord of the Rings")
	b.setEnglishTitle(lord, "The Lord of the Rings")
	b.put(fmt.Sprintf("/admin/books/%d/main", lord), ``, http.StatusOK)

	problems := b.work(taru, fmt.Sprintf(`{"decision":"same-work-as","bookId":%d}`, lord))
	if got := b.shown(taru)[kind.FieldEnglishTitle]; got != "The Lord of the Rings" {
		t.Errorf("english title = %v", got)
	}
	if len(problems) != 1 || !strings.HasPrefix(problems[0], "Taru sormusten herrasta: its english title Lord of the Rings, chosen in the log, gave way to The Lord of the Rings") {
		t.Errorf("problems = %q", problems)
	}
}

func TestApsTitlesComeAlongWhenTheMainVersionMovesOrTheOtherWorkHasNone(t *testing.T) {
	b := newBooksServer(t)
	lord := b.added(`{"typed":{"title":"The Lord of the Rings","author":"J. R. R. Tolkien"}}`)
	taru := b.added(`{"typed":{"title":"Taru sormusten herrasta","author":"J. R. R. Tolkien"}}`)
	audio := b.added(`{"typed":{"title":"Taru sormusten herrasta","author":"J. R. R. Tolkien","format":"audio"}}`)
	b.setEnglishTitle(lord, "The Lord of the Rings")
	b.setEnglishTitle(taru, "Lord of the Rings")
	if code, body := call(t, b.srv, "PATCH", fmt.Sprintf("/admin/items/%d/fields", lord), token, `{"original_title":"The Lord of the Rings","first_published":"1954"}`); code != http.StatusOK {
		t.Fatalf("titles: %d %s", code, body)
	}

	problems := b.work(lord, fmt.Sprintf(`{"decision":"same-work-as","bookId":%d}`, taru))
	if shown := b.shown(taru); shown[kind.FieldEnglishTitle] != "The Lord of the Rings" || shown[kind.FieldFirstYear] != "1954" {
		t.Errorf("the main version moved, but taru shows %v", shown)
	}
	if len(problems) != 1 || !strings.HasPrefix(problems[0], "Taru sormusten herrasta: its english title Lord of the Rings, chosen in the log, gave way to The Lord of the Rings") {
		t.Errorf("problems = %q", problems)
	}

	if problems := b.work(audio, fmt.Sprintf(`{"decision":"same-work-as","bookId":%d}`, taru)); len(problems) != 0 {
		t.Errorf("joining a work with no titles of ap's: %q", problems)
	}
	if shown := b.shown(audio); shown[kind.FieldOriginalTitle] != "The Lord of the Rings" {
		t.Errorf("audio shows %v", shown)
	}
}

func TestAWorkDecisionNeedsABookAndAKnownDecision(t *testing.T) {
	b := newBooksServer(t)
	taru := b.added(`{"typed":{"title":"Taru","author":"J. R. R. Tolkien"}}`)
	game := b.item(kind.Game, "Hades")
	for body, want := range map[string]int{
		`{"decision":"merge"}`:                                       http.StatusUnprocessableEntity,
		`{"decision":"same-work-as"}`:                                http.StatusUnprocessableEntity,
		fmt.Sprintf(`{"decision":"same-work-as","bookId":%d}`, game): http.StatusUnprocessableEntity,
		`{"decision":"same-work-as","bookId":99999}`:                 http.StatusNotFound,
		`{"decision":"separate","bookId":1}`:                         http.StatusUnprocessableEntity,
	} {
		b.put(fmt.Sprintf("/admin/books/%d/work", taru), body, want)
	}
	b.put(fmt.Sprintf("/admin/books/%d/work", game), `{"decision":"separate"}`, http.StatusUnprocessableEntity)
}

func TestTheMainVersionIsChosenByHandAndTheOldOneLeavesTheRanking(t *testing.T) {
	b := newBooksServer(t)
	taru := b.added(`{"typed":{"title":"Taru","author":"J. R. R. Tolkien"}}`)
	lord := b.added(fmt.Sprintf(`{"typed":{"title":"The Lord of the Rings","author":"J. R. R. Tolkien"},"sameWorkAs":%d}`, taru))
	hobitti := b.added(`{"typed":{"title":"Hobitti","author":"J. R. R. Tolkien"}}`)
	for _, id := range []int64{taru, lord, hobitti} {
		b.send("PATCH", fmt.Sprintf("/admin/items/%d/entry", id), `{"status":"read","scores":{"prestige":"S"}}`)
	}
	if !b.placed(taru) || b.placed(lord) {
		t.Fatalf("before: taru placed %v, lord placed %v", b.placed(taru), b.placed(lord))
	}
	b.put(fmt.Sprintf("/admin/books/%d/main", lord), ``, http.StatusOK)
	if b.placed(taru) || !b.placed(lord) {
		t.Errorf("after: taru placed %v, lord placed %v", b.placed(taru), b.placed(lord))
	}
	if page := b.edition(taru); page.Versions[0].BookID != lord || page.Versions[0].Version != "main" {
		t.Errorf("versions = %+v", page.Versions)
	}
	var lordAt, hobittiAt int
	b.d.QueryRow(`SELECT position FROM score WHERE item_id = ? AND position IS NOT NULL`, lord).Scan(&lordAt)
	b.d.QueryRow(`SELECT position FROM score WHERE item_id = ? AND position IS NOT NULL`, hobitti).Scan(&hobittiAt)
	if lordAt <= hobittiAt {
		t.Errorf("lord is at %d, above hobitti at %d; want the bottom of its tier", lordAt, hobittiAt)
	}
	game := b.item(kind.Game, "Hades")
	b.put(fmt.Sprintf("/admin/books/%d/main", game), ``, http.StatusUnprocessableEntity)
}

func (b *booksServer) placed(bookID int64) bool {
	b.t.Helper()
	return b.count(`SELECT count(*) FROM score WHERE item_id = ? AND position IS NOT NULL`, bookID) > 0
}

func TestContentsByTitleAloneMakeAKnownWorkAndNoEntry(t *testing.T) {
	b := newBooksServer(t)
	stories := b.added(`{"typed":{"title":"Kertomukset","author":"Franz Kafka"}}`)
	metamorphosis := b.added(`{"typed":{"title":"Muodonmuutos","author":"Franz Kafka"}}`)
	entries := b.count(`SELECT count(*) FROM entry`)

	b.put(fmt.Sprintf("/admin/books/%d/contents", stories), fmt.Sprintf(`[{"bookId":%d},{"title":"Nälkätaiteilija"},{"bookId":%d},{"title":"nälkätaiteilija"}]`, metamorphosis, metamorphosis), http.StatusOK)
	page := b.edition(stories)
	if len(page.Contents) != 2 || page.Contents[0].WorkID != b.workOf(metamorphosis) || page.Contents[0].BookID != metamorphosis ||
		page.Contents[1].Title != "Nälkätaiteilija" || page.Contents[1].BookID != 0 || page.Contents[1].WorkID == 0 {
		t.Fatalf("contents = %+v", page.Contents)
	}
	if n := b.count(`SELECT count(*) FROM entry`); n != entries {
		t.Errorf("%d entries, were %d", n, entries)
	}
	if also := b.edition(metamorphosis).AlsoIn; len(also) != 1 || also[0].BookID != stories || also[0].Title != "Kertomukset" {
		t.Errorf("also in = %+v", also)
	}

	hunger := page.Contents[1].WorkID
	another := b.added(`{"typed":{"title":"Erään koiran tutkimuksia","author":"Franz Kafka"}}`)
	b.put(fmt.Sprintf("/admin/books/%d/contents", another), `[{"title":"nälkätaiteilija"}]`, http.StatusOK)
	if contents := b.edition(another).Contents; len(contents) != 1 || contents[0].WorkID != hunger {
		t.Errorf("the same story by the same author is that work: %+v, want %d", contents, hunger)
	}
	byAnother := b.added(`{"typed":{"title":"Novelleja","author":"Paul Auster"}}`)
	b.put(fmt.Sprintf("/admin/books/%d/contents", byAnother), `[{"title":"Nälkätaiteilija"}]`, http.StatusOK)
	if contents := b.edition(byAnother).Contents; len(contents) != 1 || contents[0].WorkID == hunger {
		t.Errorf("a story by another author is another work: %+v", contents)
	}
}

func TestRemovingAStoryLeavesItsEntryAndWorkAlone(t *testing.T) {
	b := newBooksServer(t)
	stories := b.added(`{"typed":{"title":"Kertomukset","author":"Franz Kafka"}}`)
	metamorphosis := b.added(`{"typed":{"title":"Muodonmuutos","author":"Franz Kafka"}}`)
	b.put(fmt.Sprintf("/admin/books/%d/contents", stories), fmt.Sprintf(`[{"bookId":%d}]`, metamorphosis), http.StatusOK)
	work := b.workOf(metamorphosis)
	b.put(fmt.Sprintf("/admin/books/%d/contents", stories), `[]`, http.StatusOK)
	if contents := b.edition(stories).Contents; len(contents) != 0 {
		t.Errorf("contents = %+v", contents)
	}
	if b.workOf(metamorphosis) != work || b.count(`SELECT count(*) FROM entry WHERE item_id = ?`, metamorphosis) != 1 {
		t.Error("the story's entry or work changed")
	}
	if also := b.edition(metamorphosis).AlsoIn; len(also) != 0 {
		t.Errorf("also in = %+v", also)
	}
}

func TestABookIsReadInACollection(t *testing.T) {
	b := newBooksServer(t)
	stories := b.added(`{"typed":{"title":"Kertomukset","author":"Franz Kafka"}}`)
	metamorphosis := b.added(`{"typed":{"title":"Muodonmuutos","author":"Franz Kafka"}}`)
	b.put(fmt.Sprintf("/admin/books/%d/contents", stories), fmt.Sprintf(`[{"bookId":%d}]`, metamorphosis), http.StatusOK)
	b.put(fmt.Sprintf("/admin/books/%d/read-in", metamorphosis), fmt.Sprintf(`{"bookId":%d}`, stories), http.StatusOK)
	if in := b.edition(metamorphosis).ReadIn; in == nil || in.BookID != stories || in.Title != "Kertomukset" {
		t.Errorf("read in = %+v", in)
	}
	if code, body := call(t, b.srv, "DELETE", fmt.Sprintf("/admin/books/%d/read-in", metamorphosis), token, ""); code != http.StatusOK {
		t.Fatalf("clearing: %d %s", code, body)
	}
	if in := b.edition(metamorphosis).ReadIn; in != nil {
		t.Errorf("read in = %+v", in)
	}
	if contents := b.edition(stories).Contents; len(contents) != 1 {
		t.Errorf("clearing read-in changed the contents: %+v", contents)
	}
}

func TestABookCannotHoldItselfOrBeReadInItself(t *testing.T) {
	b := newBooksServer(t)
	stories := b.added(`{"typed":{"title":"Kertomukset","author":"Franz Kafka"}}`)
	audio := b.added(fmt.Sprintf(`{"typed":{"title":"Kertomukset","author":"Franz Kafka","format":"audio"},"sameWorkAs":%d}`, stories))
	metamorphosis := b.added(`{"typed":{"title":"Muodonmuutos","author":"Franz Kafka"}}`)
	game := b.item(kind.Game, "Hades")
	b.put(fmt.Sprintf("/admin/books/%d/read-in", metamorphosis), fmt.Sprintf(`{"bookId":%d}`, stories), http.StatusOK)

	b.wantUnchangedBy("refused contents and read-ins", func() {
		for _, refused := range []struct{ path, body string }{
			{fmt.Sprintf("/admin/books/%d/contents", stories), fmt.Sprintf(`[{"bookId":%d}]`, stories)},
			{fmt.Sprintf("/admin/books/%d/contents", stories), fmt.Sprintf(`[{"bookId":%d}]`, audio)},
			{fmt.Sprintf("/admin/books/%d/contents", metamorphosis), fmt.Sprintf(`[{"bookId":%d}]`, stories)},
			{fmt.Sprintf("/admin/books/%d/contents", stories), `[{"title":""}]`},
			{fmt.Sprintf("/admin/books/%d/contents", stories), fmt.Sprintf(`[{"bookId":%d,"title":"Linna"}]`, metamorphosis)},
			{fmt.Sprintf("/admin/books/%d/contents", stories), fmt.Sprintf(`[{"bookId":%d}]`, game)},
			{fmt.Sprintf("/admin/books/%d/contents", game), `[{"title":"Linna"}]`},
			{fmt.Sprintf("/admin/books/%d/read-in", stories), fmt.Sprintf(`{"bookId":%d}`, stories)},
			{fmt.Sprintf("/admin/books/%d/read-in", stories), fmt.Sprintf(`{"bookId":%d}`, audio)},
			{fmt.Sprintf("/admin/books/%d/read-in", stories), fmt.Sprintf(`{"bookId":%d}`, metamorphosis)},
			{fmt.Sprintf("/admin/books/%d/read-in", stories), fmt.Sprintf(`{"bookId":%d}`, game)},
		} {
			b.put(refused.path, refused.body, http.StatusUnprocessableEntity)
		}
	})
}

func TestAHandAddedBookWithoutASiteRowCanBeDeleted(t *testing.T) {
	b := newBooksServer(t)
	b.knowCatalogues()
	taru := b.added(`{"ref":"finna:helmet.1"}`)
	work := b.workOf(taru)
	lord := b.added(fmt.Sprintf(`{"typed":{"title":"The Lord of the Rings","author":"J. R. R. Tolkien"},"sameWorkAs":%d}`, taru))

	if code, body := call(t, b.srv, "DELETE", fmt.Sprintf("/admin/items/%d", lord), token, ""); code != http.StatusNoContent {
		t.Fatalf("delete lord: %d %s", code, body)
	}
	if n := b.count(`SELECT count(*) FROM item WHERE id = ?`, work); n != 1 {
		t.Error("the work went while taru is still a version of it")
	}
	if code, body := call(t, b.srv, "DELETE", fmt.Sprintf("/admin/items/%d", taru), token, ""); code != http.StatusNoContent {
		t.Fatalf("delete taru: %d %s", code, body)
	}
	if n := b.count(`SELECT count(*) FROM item WHERE kind IN (?, ?)`, kind.Book, kind.Work); n != 0 {
		t.Errorf("%d books or works left", n)
	}
	if n := b.count(`SELECT count(*) FROM record_claim WHERE source IN (?, ?, ?, ?, ?)`, record.SourceBookEdition, record.SourceBookCredits, record.SourceBookVersion, record.SourceFinna, record.SourceBookWork); n != 0 {
		t.Errorf("%d claims left", n)
	}
}

func TestABookWithASiteRowCannotBeDeleted(t *testing.T) {
	b := newBooksServer(t)
	b.importFile(plagueFile)
	plague := b.idOf("The Plague")
	b.put(fmt.Sprintf("/admin/books/%d/edition", plague), `{"confirm":"suggested"}`, http.StatusOK)
	b.wantUnchangedBy("a refused delete", func() {
		if code, body := call(t, b.srv, "DELETE", fmt.Sprintf("/admin/items/%d", plague), token, ""); code != http.StatusUnprocessableEntity {
			t.Errorf("delete: %d %s", code, body)
		}
	})
}

func TestEveryWriteAsksNoCatalogueWhileHoldingTheBooks(t *testing.T) {
	b := newBooksServer(t)
	b.knowCatalogues()
	asks := 0
	writeMeanwhile := func() {
		asks++
		done := make(chan struct{})
		go func() {
			defer close(done)
			release := b.st.HoldBooks()
			release()
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("the books were held while a catalogue was asked")
		}
	}
	b.finna.during, b.openLibrary.during = writeMeanwhile, writeMeanwhile
	taru := b.added(`{"ref":"finna:helmet.1"}`)
	b.put(fmt.Sprintf("/admin/books/%d/edition", taru), `{"ref":"open-library:/books/OL1M"}`, http.StatusOK)
	b.search("taru")
	if asks < 4 {
		t.Errorf("asked %d times", asks)
	}
}

func TestFactsAreLookedUpAfterAnAddAnEditionAConfirmationAndAWorkChange(t *testing.T) {
	b := newBooksServer(t)
	b.knowCatalogues()
	started := make(chan struct{}, 8)
	facts, err := syncs.New(t.Context(), books.FactsSyncName, books.AuthorProposer.Source, func(context.Context, *syncs.Progress) error {
		started <- struct{}{}
		return nil
	}, b.st, nil)
	if err != nil {
		t.Fatal(err)
	}
	b.importFile(storyGraphFile(storyGraphRow("Linna", "Franz Kafka", kafkaISBN, "read")))
	linna := b.idOf("Linna")
	b.serve(facts)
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
	taru := b.added(`{"ref":"finna:helmet.1"}`)
	wantStarted("an add")
	b.put(fmt.Sprintf("/admin/books/%d/edition", taru), `{"ref":"open-library:/books/OL1M"}`, http.StatusOK)
	wantStarted("an edition from a catalogue")
	b.work(taru, `{"decision":"separate"}`)
	wantStarted("a work change")
	b.put(fmt.Sprintf("/admin/books/%d/edition", linna), `{"confirm":"suggested"}`, http.StatusOK)
	wantStarted("a confirmed edition")
}
