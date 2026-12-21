package openlibrary_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/openlibrary"
)

func clientAnswering(t *testing.T, body string, onRequest func(r *http.Request)) *openlibrary.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != "pennanen.dev log" {
			t.Errorf("user agent = %q", r.Header.Get("User-Agent"))
		}
		if onRequest != nil {
			onRequest(r)
		}
		w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	client := openlibrary.NewClient()
	client.BaseURL = server.URL
	return client
}

const rutto = `{"numFound":3,"docs":[
	{"author_name":["Albert Camus"],"first_publish_year":1942,"key":"/works/OL1230715W","title":"La Peste",
		"editions":{"numFound":282,"docs":[{"key":"/books/OL16834953M","title":"Rutto.","language":["fin"],"publish_date":["1969"]}]}},
	{"author_name":["Albert Camus","Juha Mannerkorpi"],"first_publish_year":1948,"key":"/works/OL46233981W","title":"Rutto",
		"editions":{"numFound":11,"docs":[{"key":"/books/OL64016528M","title":"Rutto","language":["fin"],"publisher":["Otava"],"publish_date":["2009"],"isbn":["9789511242192","9511242199"]}]}},
	{"author_name":["Someone"],"first_publish_year":1999,"key":"/works/OL1W","title":"No edition shown"}]}`

func TestSearchBuildsEachEditionFromItsOwnValues(t *testing.T) {
	var asked url.Values
	client := clientAnswering(t, rutto, func(r *http.Request) { asked = r.URL.Query() })
	found, err := client.Search(context.Background(), "Rutto Camus")
	if err != nil {
		t.Fatal(err)
	}
	if asked.Get("q") != "Rutto Camus" {
		t.Errorf("asked %v", asked)
	}
	for _, field := range []string{"editions", "editions.key", "editions.title", "editions.publisher", "editions.publish_date", "editions.isbn", "editions.language", "editions.format", "editions.number_of_pages"} {
		if !slices.Contains(strings.Split(asked.Get("fields"), ","), field) {
			t.Errorf("field %s not asked in %q", field, asked.Get("fields"))
		}
	}
	if len(found) != 2 {
		t.Fatalf("found = %+v", found)
	}
	if found[0].Key != "/books/OL16834953M" || !reflect.DeepEqual(found[0].Authors, []string{"Albert Camus"}) {
		t.Errorf("first = %+v", found[0])
	}
	wantFirst := reading.BookEdition{Title: "Rutto.", Year: "1969", Language: "fin", ChosenOn: reading.EditionFromOpenLibrary}
	if got := found[0].Edition(); !reflect.DeepEqual(got, wantFirst) {
		t.Errorf("edition = %+v, want %+v", got, wantFirst)
	}
	wantSecond := reading.BookEdition{Title: "Rutto", Publisher: "Otava", Year: "2009", ISBN: "9789511242192", Language: "fin", ChosenOn: reading.EditionFromOpenLibrary}
	if got := found[1].Edition(); !reflect.DeepEqual(got, wantSecond) {
		t.Errorf("edition = %+v, want %+v", got, wantSecond)
	}
	if found[1].Key != "/books/OL64016528M" || found[1].FirstYear != "1948" {
		t.Errorf("second = %+v", found[1])
	}
}

func TestEditionFormatsAndPagesComeFromTheEdition(t *testing.T) {
	client := clientAnswering(t, `{"docs":[{"author_name":["Franz Kafka"],"first_publish_year":1915,"key":"/works/OL498556W","title":"Die Verwandlung",
		"editions":{"docs":[
			{"key":"/books/OL24506210M","title":"Metamorphosis","language":["eng"],"publisher":["Project Gutenberg"],"format":["E-book"],"publish_date":["2005-08-17"]}]}}]}`, nil)
	found, err := client.Search(context.Background(), "kafka")
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 {
		t.Fatalf("found = %+v", found)
	}
	want := reading.BookEdition{Title: "Metamorphosis", Publisher: "Project Gutenberg", Year: "2005", Format: reading.FormatEBook, Language: "eng", ChosenOn: reading.EditionFromOpenLibrary}
	if got := found[0].Edition(); !reflect.DeepEqual(got, want) {
		t.Errorf("edition = %+v, want %+v", got, want)
	}
}

func TestAPaperbackEditionKnowsItsPagesAndYearFromAWrittenDate(t *testing.T) {
	client := clientAnswering(t, `{"docs":[{"author_name":["A"],"key":"/works/W","title":"T",
		"editions":{"docs":[{"key":"/books/OL1M","title":"Paper","format":["Paperback"],"number_of_pages":[120],"publish_date":["March 5, 1999"]}]}},
		{"author_name":["A"],"key":"/works/W2","title":"T2",
		"editions":{"docs":[{"key":"/books/OL2M","title":"Paper","format":["Hardcover"],"number_of_pages":120}]}}]}`, nil)
	found, err := client.Search(context.Background(), "t")
	if err != nil {
		t.Fatal(err)
	}
	want := reading.BookEdition{Title: "Paper", Year: "1999", Pages: 120, Format: reading.FormatPrint, ChosenOn: reading.EditionFromOpenLibrary}
	if len(found) != 2 || found[0].Edition().Pages != 120 || found[1].Edition().Pages != 120 || found[1].Edition().Format != reading.FormatPrint {
		t.Fatalf("found = %+v", found)
	}
	if got := found[0].Edition(); !reflect.DeepEqual(got, want) {
		t.Errorf("edition = %+v, want %+v", got, want)
	}
}

func TestTheFirstYearIsKnownWhenTheMatchingResultsAgree(t *testing.T) {
	client := clientAnswering(t, `{"docs":[
		{"title":"The Plague","author_name":["Albert Camus"],"first_publish_year":1947},
		{"title":"the plague","author_name":["Albert Camus","Stuart Gilbert"],"first_publish_year":1947},
		{"title":"The Plague Dogs","author_name":["Richard Adams"],"first_publish_year":1977}]}`,
		func(r *http.Request) {
			if r.URL.Query().Get("title") != "The Plague" || r.URL.Query().Get("author") != "Albert Camus" {
				t.Errorf("asked %s", r.URL)
			}
		})
	year, err := client.FirstYear(context.Background(), "The Plague", "Albert Camus")
	if err != nil {
		t.Fatal(err)
	}
	if year != "1947" {
		t.Errorf("year = %q", year)
	}
}

func TestTheFirstYearIsEmptyWhenResultsDisagree(t *testing.T) {
	client := clientAnswering(t, `{"docs":[
		{"title":"The Plague","author_name":["Albert Camus"],"first_publish_year":1947},
		{"title":"The Plague","author_name":["Albert Camus"],"first_publish_year":1991}]}`, nil)
	year, err := client.FirstYear(context.Background(), "The Plague", "Albert Camus")
	if err != nil {
		t.Fatal(err)
	}
	if year != "" {
		t.Errorf("year = %q, want none", year)
	}
}

func TestTheFirstYearIsEmptyWhenNothingMatchesTheTitleAndAuthor(t *testing.T) {
	client := clientAnswering(t, `{"docs":[
		{"title":"The Plague Dogs","author_name":["Richard Adams"],"first_publish_year":1977},
		{"title":"The Plague","author_name":["Someone Else"],"first_publish_year":2001}]}`, nil)
	year, err := client.FirstYear(context.Background(), "The Plague", "Albert Camus")
	if err != nil {
		t.Fatal(err)
	}
	if year != "" {
		t.Errorf("year = %q, want none", year)
	}
}

func TestAFailingOpenLibraryIsAnError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()
	client := openlibrary.NewClient()
	client.BaseURL = server.URL
	if _, err := client.Search(context.Background(), "x"); err == nil {
		t.Error("want an error")
	}
}

func TestAnEditionIsFetchedAgainByItsKey(t *testing.T) {
	var asked url.Values
	client := clientAnswering(t, rutto, func(r *http.Request) { asked = r.URL.Query() })
	found, err := client.Edition(context.Background(), "/books/OL64016528M")
	if err != nil {
		t.Fatal(err)
	}
	if asked.Get("q") != "edition_key:OL64016528M" || !strings.Contains(asked.Get("fields"), "editions.isbn") {
		t.Errorf("asked %v", asked)
	}
	if found.Key != "/books/OL64016528M" || found.Title != "Rutto" || found.ISBN != "9789511242192" || !reflect.DeepEqual(found.Authors, []string{"Albert Camus", "Juha Mannerkorpi"}) {
		t.Errorf("found = %+v", found)
	}
}

func TestAnEditionOpenLibraryNoLongerShowsIsNotFound(t *testing.T) {
	asked := 0
	client := clientAnswering(t, rutto, func(r *http.Request) { asked++ })
	for _, key := range []string{"/books/OL999M", "/works/OL1W", "/books/OL1M OR x", ""} {
		if _, err := client.Edition(context.Background(), key); !errors.Is(err, openlibrary.ErrNoEdition) {
			t.Errorf("%q: err = %v", key, err)
		}
	}
	if asked != 1 {
		t.Errorf("asked %d times, want only for the well-formed key", asked)
	}
}
