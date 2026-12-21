package api_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/api"
	"github.com/pennane/pennanen.dev/apps/log/internal/platform/db"
	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/rule"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/books"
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
	t       *testing.T
	d       *sql.DB
	srv     *httptest.Server
	st      *store.Store
	authors *rulePasses
	shelves *rulePasses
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
	b.srv = httptest.NewServer((&api.Server{Store: b.st, AdminToken: token}).Handler())
	t.Cleanup(b.srv.Close)
	return b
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
