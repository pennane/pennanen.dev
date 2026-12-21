package wikidata_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/source/wikidata"
)

type fakeWikidata struct {
	mu      sync.Mutex
	queries []string
	answers []func(w http.ResponseWriter, query string)
	waited  []time.Duration
	client  *wikidata.Client
}

func newFake(t *testing.T, answers ...func(w http.ResponseWriter, query string)) *fakeWikidata {
	t.Helper()
	fake := &fakeWikidata{answers: answers}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		if r.Method != http.MethodPost || r.URL.Path != "/sparql" {
			t.Errorf("asked %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("User-Agent") != "pennanen.dev log" {
			t.Errorf("user agent = %q", r.Header.Get("User-Agent"))
		}
		query := r.FormValue("query")
		fake.queries = append(fake.queries, query)
		answer := fake.answers[min(len(fake.queries), len(fake.answers))-1]
		answer(w, query)
	}))
	t.Cleanup(server.Close)
	fake.client = wikidata.NewClient()
	fake.client.BaseURL = server.URL
	fake.client.Wait = func(ctx context.Context, d time.Duration) error {
		fake.waited = append(fake.waited, d)
		return nil
	}
	return fake
}

func bindings(rows ...string) func(w http.ResponseWriter, query string) {
	return func(w http.ResponseWriter, query string) {
		fmt.Fprintf(w, `{"results":{"bindings":[%s]}}`, strings.Join(rows, ","))
	}
}

func entity(name, id string) string {
	return fmt.Sprintf(`"%s":{"type":"uri","value":"http://www.wikidata.org/entity/%s"}`, name, id)
}

func literal(name, value, language string) string {
	if language == "" {
		return fmt.Sprintf(`"%s":{"type":"literal","value":%q}`, name, value)
	}
	return fmt.Sprintf(`"%s":{"type":"literal","value":%q,"xml:lang":%q}`, name, value, language)
}

func row(parts ...string) string {
	return "{" + strings.Join(parts, ",") + "}"
}

func workRow(work, author, key, value, language string) string {
	return row(entity("w", work), entity("a", author), literal("k", key, ""), literal("v", value, language))
}

func TestAllNamesAreResolvedInOneRequest(t *testing.T) {
	var names []string
	for i := range 54 {
		names = append(names, fmt.Sprintf("Author %d", i))
	}
	fake := newFake(t, bindings(
		row(literal("n", "Author 0", ""), entity("a", "Q1")),
		row(literal("n", "Author 0", ""), entity("a", "Q2")),
		row(literal("n", "Author 7", ""), entity("a", "Q3")),
	))
	found, err := fake.client.Authors(context.Background(), names)
	if err != nil {
		t.Fatal(err)
	}
	if len(fake.queries) != 1 {
		t.Errorf("requests = %d, want 1", len(fake.queries))
	}
	want := map[string][]string{"Author 0": {"Q1", "Q2"}, "Author 7": {"Q3"}}
	if !reflect.DeepEqual(found, want) {
		t.Errorf("found = %v, want %v", found, want)
	}
}

func TestNamesWithQuotesAndBackslashesAreEscapedInTheQuery(t *testing.T) {
	fake := newFake(t, bindings())
	if _, err := fake.client.Authors(context.Background(), []string{`Dan "Ten" O\Brien`}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fake.queries[0], `"Dan \"Ten\" O\\Brien"@en`) {
		t.Errorf("query = %s", fake.queries[0])
	}
}

func TestNoNamesAskNothing(t *testing.T) {
	fake := newFake(t, bindings())
	found, err := fake.client.Authors(context.Background(), nil)
	if err != nil || len(found) != 0 || len(fake.queries) != 0 {
		t.Errorf("found = %v, err = %v, requests = %d", found, err, len(fake.queries))
	}
}

func TestWorksAreAskedForFortyFiveAuthorsAtATime(t *testing.T) {
	var ids []string
	for i := range 100 {
		ids = append(ids, fmt.Sprintf("Q%d", i+1))
	}
	fake := newFake(t, bindings())
	if _, err := fake.client.WorksOf(context.Background(), ids); err != nil {
		t.Fatal(err)
	}
	var sizes []int
	for _, query := range fake.queries {
		sizes = append(sizes, len(regexp.MustCompile(`wd:Q\d+`).FindAllString(query, -1)))
	}
	if !reflect.DeepEqual(sizes, []int{45, 45, 10}) {
		t.Errorf("authors per request = %v", sizes)
	}
}

func TestAWorkGathersItsTitlesYearAndSitelinks(t *testing.T) {
	fake := newFake(t, bindings(
		workRow("Q10", "Q1", "label-en", "The Plague", ""),
		workRow("Q10", "Q1", "label-fi", "Rutto", ""),
		workRow("Q10", "Q1", "alt-en", "The Pest", ""),
		workRow("Q10", "Q1", "orig", "La Peste", "fr"),
		workRow("Q10", "Q1", "lang", "fr", ""),
		workRow("Q10", "Q1", "year", "1948", ""),
		workRow("Q10", "Q1", "year", "1947", ""),
		workRow("Q10", "Q1", "links", "112", ""),
		row(entity("w", "Q10"), entity("a", "Q1"), literal("k", "label-en", "")),
		row(entity("w", "Q10"), entity("a", "Q1"), literal("v", "Orphan", "")),
	))
	works, err := fake.client.WorksOf(context.Background(), []string{"Q1"})
	if err != nil {
		t.Fatal(err)
	}
	want := []wikidata.Work{{
		ID: "Q10", AuthorID: "Q1", EnglishTitle: "The Plague", OriginalTitle: "La Peste", FirstYear: "1947",
		Titles: []string{"La Peste", "Rutto", "The Pest", "The Plague"}, Sitelinks: 112,
	}}
	if !reflect.DeepEqual(works, want) {
		t.Errorf("works = %+v, want %+v", works, want)
	}
}

func TestTheEnglishTitleFallsBackToTheMultilingualLabel(t *testing.T) {
	fake := newFake(t, bindings(workRow("Q10", "Q1", "label-mul", "Dune", "")))
	works, err := fake.client.WorksOf(context.Background(), []string{"Q1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(works) != 1 || works[0].EnglishTitle != "Dune" {
		t.Errorf("works = %+v", works)
	}
}

func TestSeveralOriginalTitlesKeepTheOneInTheWorksLanguage(t *testing.T) {
	fake := newFake(t, bindings(
		workRow("Q10", "Q1", "orig", "Cien años de soledad", "es"),
		workRow("Q10", "Q1", "orig", "One Hundred Years of Solitude", "en"),
		workRow("Q10", "Q1", "lang", "es", ""),
	))
	works, err := fake.client.WorksOf(context.Background(), []string{"Q1"})
	if err != nil {
		t.Fatal(err)
	}
	if works[0].OriginalTitle != "Cien años de soledad" {
		t.Errorf("original title = %q", works[0].OriginalTitle)
	}
}

func TestSeveralOriginalTitlesNoneInTheWorksLanguageGiveNone(t *testing.T) {
	fake := newFake(t, bindings(
		workRow("Q10", "Q1", "orig", "Cien años de soledad", "es"),
		workRow("Q10", "Q1", "orig", "One Hundred Years of Solitude", "en"),
		workRow("Q10", "Q1", "lang", "de", ""),
	))
	works, err := fake.client.WorksOf(context.Background(), []string{"Q1"})
	if err != nil {
		t.Fatal(err)
	}
	if works[0].OriginalTitle != "" {
		t.Errorf("original title = %q, want none", works[0].OriginalTitle)
	}
}

func TestAWorkWrittenByTwoAuthorsIsListedForBoth(t *testing.T) {
	fake := newFake(t, bindings(
		workRow("Q10", "Q2", "label-en", "Good Omens", ""),
		workRow("Q10", "Q1", "label-en", "Good Omens", ""),
	))
	works, err := fake.client.WorksOf(context.Background(), []string{"Q1", "Q2"})
	if err != nil {
		t.Fatal(err)
	}
	if len(works) != 2 || works[0].AuthorID != "Q1" || works[1].AuthorID != "Q2" {
		t.Errorf("works = %+v", works)
	}
}

func TestWorksSkipEditionsOfOtherItems(t *testing.T) {
	fake := newFake(t, bindings())
	if _, err := fake.client.WorksOf(context.Background(), []string{"Q1"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fake.queries[0], "FILTER NOT EXISTS") || !strings.Contains(fake.queries[0], "wdt:P629") {
		t.Errorf("query = %s", fake.queries[0])
	}
}

func TestAnAuthorIdThatIsNotAnItemIdIsRefused(t *testing.T) {
	fake := newFake(t, bindings())
	if _, err := fake.client.WorksOf(context.Background(), []string{"Q1 } DROP"}); err == nil {
		t.Error("want an error")
	}
	if len(fake.queries) != 0 {
		t.Error("nothing should be asked")
	}
}

func TestAuthorDetailsAreKeyedById(t *testing.T) {
	fake := newFake(t, bindings(
		workRow("", "Q1", "label-en", "Albert Camus", ""),
		workRow("", "Q1", "born", "1913", ""),
		workRow("", "Q1", "died", "1960", ""),
		workRow("", "Q1", "country", "France", ""),
		workRow("", "Q2", "label-mul", "Madonna", ""),
		workRow("", "Q2", "country", "Italy", ""),
		workRow("", "Q2", "country", "United States", ""),
	))
	people, err := fake.client.AuthorDetails(context.Background(), []string{"Q1", "Q2"})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]wikidata.Person{
		"Q1": {ID: "Q1", Name: "Albert Camus", Born: "1913", Died: "1960", Country: "France"},
		"Q2": {ID: "Q2", Name: "Madonna"},
	}
	if !reflect.DeepEqual(people, want) {
		t.Errorf("people = %+v, want %+v", people, want)
	}
}

func busy(retryAfter string) func(w http.ResponseWriter, query string) {
	return func(w http.ResponseWriter, query string) {
		if retryAfter != "" {
			w.Header().Set("Retry-After", retryAfter)
		}
		w.WriteHeader(http.StatusTooManyRequests)
	}
}

func TestBusyOnceIsRetriedAfterTheTimeAsked(t *testing.T) {
	fake := newFake(t, busy("7"), bindings(row(literal("n", "Albert Camus", ""), entity("a", "Q1"))))
	found, err := fake.client.Authors(context.Background(), []string{"Albert Camus"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fake.waited, []time.Duration{7 * time.Second}) {
		t.Errorf("waited = %v", fake.waited)
	}
	if !reflect.DeepEqual(found["Albert Camus"], []string{"Q1"}) {
		t.Errorf("found = %v", found)
	}
}

func TestTheWaitIsCappedAtAMinute(t *testing.T) {
	fake := newFake(t, busy("3600"), bindings())
	if _, err := fake.client.Authors(context.Background(), []string{"x"}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fake.waited, []time.Duration{time.Minute}) {
		t.Errorf("waited = %v", fake.waited)
	}
}

func TestBusyTwiceIsErrBusy(t *testing.T) {
	fake := newFake(t, busy("1"), busy("1"))
	_, err := fake.client.Authors(context.Background(), []string{"x"})
	if !errors.Is(err, wikidata.ErrBusy) {
		t.Errorf("err = %v", err)
	}
	if len(fake.queries) != 2 {
		t.Errorf("requests = %d, want 2", len(fake.queries))
	}
}

func TestAServerErrorIsAnError(t *testing.T) {
	fake := newFake(t, func(w http.ResponseWriter, query string) { w.WriteHeader(http.StatusBadGateway) })
	if _, err := fake.client.Authors(context.Background(), []string{"x"}); err == nil || errors.Is(err, wikidata.ErrBusy) {
		t.Errorf("err = %v", err)
	}
}
