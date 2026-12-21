package finna_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/finna"
)

func recordsFrom(t *testing.T, body string) []finna.Record {
	t.Helper()
	var records []finna.Record
	if err := json.Unmarshal([]byte(body), &records); err != nil {
		t.Fatal(err)
	}
	return records
}

func TestTheOriginalTitleLosesItsFinnishSuffix(t *testing.T) {
	records := recordsFrom(t, `[{"title":"Vuonna 1984","uniformTitles":["1984. Suomi"]}]`)
	if got := finna.OriginalTitleAmong(records); got != "1984" {
		t.Errorf("original title = %q", got)
	}
}

func TestRecordsThatDisagreeOnTheOriginalTitleGiveNone(t *testing.T) {
	records := recordsFrom(t, `[
		{"title":"Marsilaiset, painukaa kotiin","uniformTitles":["Martians, go home"]},
		{"title":"Kuoleman nimi","uniformTitles":["The name of the game is death"]}]`)
	if got := finna.OriginalTitleAmong(records); got != "" {
		t.Errorf("original title = %q, want none", got)
	}
}

func TestSpellingsOfOneOriginalTitleAgree(t *testing.T) {
	records := recordsFrom(t, `[{"title":"Halkaistu varakreivi","uniformTitles":["Il barone Rambante","Il barone rambante [= rampante]"]}]`)
	if got := finna.OriginalTitleAmong(records); got != "Il barone rambante" {
		t.Errorf("original title = %q", got)
	}
}

func TestRecordsWithoutAnOriginalTitleGiveNone(t *testing.T) {
	records := recordsFrom(t, `[{"title":"Kalevala"}]`)
	if got := finna.OriginalTitleAmong(records); got != "" {
		t.Errorf("original title = %q", got)
	}
}

func TestTheWriterIsNamedFirstNameFirst(t *testing.T) {
	record := recordsFrom(t, `[{"title":"Hobitti","nonPresenterAuthors":[
		{"name":"Tolkien, J. R. R.","role":"kirjoittaja"},
		{"name":"Salo, Kersti","role":"kääntäjä"},
		{"name":"Kuvittaja, Kalle","role":"kuvittaja"}]}]`)[0]
	if got, want := record.Writers(), []string{"J. R. R. Tolkien"}; !reflect.DeepEqual(got, want) {
		t.Errorf("writers = %v, want %v", got, want)
	}
	if got, want := record.Edition().Translators, []string{"Kersti Salo"}; !reflect.DeepEqual(got, want) {
		t.Errorf("translators = %v, want %v", got, want)
	}
}

func TestPagesAreTheFirstNumberOfThePhysicalDescription(t *testing.T) {
	for description, want := range map[string]int{
		"1182, [3] s., [1] taitekarttalehti": 1182,
		"1014 sivua : kuvitettu":             1014,
		"kuvitettu":                          0,
	} {
		record := recordsFrom(t, `[{"title":"x","physicalDescriptions":["`+description+`"]}]`)[0]
		if got := record.Edition().Pages; got != want {
			t.Errorf("%q: pages = %d, want %d", description, got, want)
		}
	}
}

func TestTheEditionCarriesWhatTheRecordKnows(t *testing.T) {
	record := recordsFrom(t, `[{"id":"helmet.1","title":"Hobitti","year":"2012","publishers":["WSOY"],
		"isbns":["9789510123456 (sid.)","9789510654321"],"languages":["fin"],"formats":[{"value":"0/Book/"},{"value":"1/Book/Book/"}]}]`)[0]
	want := reading.BookEdition{
		Title: "Hobitti", Publisher: "WSOY", Year: "2012", ISBN: "9789510123456",
		Format: reading.FormatPrint, Language: "fin", ChosenOn: reading.EditionFromFinna,
	}
	if got := record.Edition(); !reflect.DeepEqual(got, want) {
		t.Errorf("edition = %+v, want %+v", got, want)
	}
}

func TestARecordKeepsItsJSONAsReceived(t *testing.T) {
	received := `{"id":"helmet.1","title":"Hobitti","isbns":["9789510123456"],"somethingNew":[1,2]}`
	kept := recordsFrom(t, "["+received+"]")[0]
	marshalled, err := json.Marshal(kept)
	if err != nil {
		t.Fatal(err)
	}
	if string(marshalled) != received {
		t.Errorf("kept %s", marshalled)
	}
	if _, err := reading.Read(record.SourceFinna, marshalled); err != nil {
		t.Errorf("the Finna reader cannot read it: %v", err)
	}
}

func finnaServer(t *testing.T, onRequest func(r *http.Request)) *finna.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != "pennanen.dev log" {
			t.Errorf("user agent = %q", r.Header.Get("User-Agent"))
		}
		if onRequest != nil {
			onRequest(r)
		}
		w.Write([]byte(`{"status":"OK","records":[
			{"id":"a","title":"Hobitti","isbns":["9789510123456 (sid.)"]},
			{"id":"b","title":"Toinen","isbns":["9789510999999"]}]}`))
	}))
	t.Cleanup(server.Close)
	client := finna.NewClient()
	client.BaseURL = server.URL
	return client
}

func TestByISBNKeepsOnlyRecordsWithThatISBN(t *testing.T) {
	var asked string
	client := finnaServer(t, func(r *http.Request) {
		asked = r.URL.RawQuery
		for _, field := range []string{"id", "title", "year", "publishers", "isbns", "uniformTitles", "physicalDescriptions", "nonPresenterAuthors", "languages", "formats"} {
			if !strings.Contains(r.URL.Query().Encode(), "field%5B%5D="+field) {
				t.Errorf("field %s not requested in %s", field, r.URL.RawQuery)
			}
		}
	})
	records, err := client.ByISBN(context.Background(), "9789510123456")
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].Edition().Title != "Hobitti" {
		t.Errorf("records = %+v", records)
	}
	if !strings.Contains(asked, "lookfor=9789510123456") || !strings.Contains(asked, "type=Identifier") {
		t.Errorf("asked %s", asked)
	}
}

func TestSearchReturnsWhatFinnaFound(t *testing.T) {
	client := finnaServer(t, func(r *http.Request) {
		if r.URL.Query().Get("lookfor") != "hobitti tolkien" {
			t.Errorf("lookfor = %q", r.URL.Query().Get("lookfor"))
		}
	})
	records, err := client.Search(context.Background(), "hobitti tolkien")
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 {
		t.Errorf("records = %d", len(records))
	}
}

func TestAFailingFinnaIsAnError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()
	client := finna.NewClient()
	client.BaseURL = server.URL
	if _, err := client.ByISBN(context.Background(), "9789510123456"); err == nil {
		t.Error("want an error")
	}
}
