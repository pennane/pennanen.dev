package openlibrary_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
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

func TestSearchFindsEditionsToChooseFrom(t *testing.T) {
	client := clientAnswering(t, `{"docs":[{"key":"/works/OL1W","title":"The Plague","author_name":["Albert Camus"],
		"first_publish_year":1947,"publisher":["Penguin","Vintage"],"isbn":["0140274561","9780140274561"],"language":["eng","fre"]}]}`,
		func(r *http.Request) {
			if r.URL.Path != "/search.json" || r.URL.Query().Get("q") != "plague camus" {
				t.Errorf("asked %s", r.URL)
			}
		})
	found, err := client.Search(context.Background(), "plague camus")
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 {
		t.Fatalf("found = %+v", found)
	}
	want := reading.BookEdition{
		Title: "The Plague", Publisher: "Penguin", ISBN: "9780140274561",
		Language: "eng", ChosenOn: reading.EditionFromOpenLibrary,
	}
	if got := found[0].Edition(); !reflect.DeepEqual(got, want) {
		t.Errorf("edition = %+v, want %+v", got, want)
	}
	if !reflect.DeepEqual(found[0].Authors, []string{"Albert Camus"}) || found[0].FirstYear != "1947" {
		t.Errorf("found = %+v", found[0])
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
