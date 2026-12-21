package finna_test

import (
	"context"
	"encoding/json"
	"errors"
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

func TestPagesAreReadOnlyWhenTheDescriptionSaysThem(t *testing.T) {
	for description, want := range map[string]int{
		"1182, [3] s., [1] taitekarttalehti : karttoja": 1182,
		"1014 sivua : kuvitettu - 1 taitekartta":        1014,
		"1 verkkoaineisto (577 sivua)":                  577,
		"1 verkkoaineisto (24 h 17 min)":                0,
		"1 äänikas. : dolby":                            0,
		"12h 4 min + 1 cd-rom (mp3)":                    0,
		"xx, 321 sivua":                                 321,
		"981, [2] sivua":                                981,
		"302, [3] S.":                                   302,
		"531 S. [1]":                                    531,
		"531":                                           531,
		"46 lehteä":                                     0,
		"kuvitettu":                                     0,
	} {
		record := recordsFrom(t, `[{"title":"x","physicalDescriptions":["`+description+`"]}]`)[0]
		if got := record.Edition().Pages; got != want {
			t.Errorf("%q: pages = %d, want %d", description, got, want)
		}
	}
}

func TestOnlyAValidISBNBecomesTheEditionsISBN(t *testing.T) {
	for listed, want := range map[string]string{
		"190573":                 "",
		"sid.":                   "",
		"951-0-13208-X":          "951013208X",
		"978-951-0-50583-0":      "9789510505830",
		"978-951-1-39005-3 MP3":  "9789511390053",
		"0-8014-2199-3 inbunden": "0801421993",
		"978-951-0-50583-1":      "",
	} {
		record := recordsFrom(t, `[{"title":"x","isbns":["`+listed+`"]}]`)[0]
		if got := record.Edition().ISBN; got != want {
			t.Errorf("%q: isbn = %q, want %q", listed, got, want)
		}
	}
}

func TestAnInvalidISBNIsSkippedForTheNextValidOne(t *testing.T) {
	record := recordsFrom(t, `[{"title":"x","isbns":["190573","978-951-0-50583-0"]}]`)[0]
	if got := record.Edition().ISBN; got != "9789510505830" {
		t.Errorf("isbn = %q", got)
	}
}

func TestTranslatorsLoseTheirBracketedNote(t *testing.T) {
	record := recordsFrom(t, `[{"title":"Vuonna 1984","nonPresenterAuthors":[
		{"name":"Orwell, George","role":"kirjoittaja"},
		{"name":"Mattila, Raija (kääntäjä)","role":"kääntäjä"}]}]`)[0]
	if got, want := record.Edition().Translators, []string{"Raija Mattila"}; !reflect.DeepEqual(got, want) {
		t.Errorf("translators = %v, want %v", got, want)
	}
}

func TestSuomMeansTranslatorAndOneRoleCanHoldSeveral(t *testing.T) {
	record := recordsFrom(t, `[{"title":"x","nonPresenterAuthors":[
		{"name":"Orwell, George","role":"kirjoittaja"},
		{"name":"Talvitie, Oiva","role":"suom"},
		{"name":"Kafka, Franz","role":"kirjoittaja, kääntäjä"}]}]`)[0]
	if got, want := record.Writers(), []string{"George Orwell", "Franz Kafka"}; !reflect.DeepEqual(got, want) {
		t.Errorf("writers = %v, want %v", got, want)
	}
	if got, want := record.Edition().Translators, []string{"Oiva Talvitie"}; !reflect.DeepEqual(got, want) {
		t.Errorf("translators = %v, want %v", got, want)
	}
}

func TestWithoutAWriterRolePeopleWithNoRoleAreWritersExceptTranslators(t *testing.T) {
	record := recordsFrom(t, `[{"title":"x","nonPresenterAuthors":[
		{"name":"Poe, Edgar Allan"},
		{"name":"Allan Poe, Edgar"},
		{"name":"Poe, Edgar Allan"},
		{"name":"Idman, Niilo"},
		{"name":"Idman, Niilo (kääntäjä)","role":"kääntäjä"},
		{"name":"Ahmavaara, Eero","role":"tekijä"},
		{"name":"Vuorisalo, Pauli","role":"kuvittaja"},
		{"name":"Lukija, Lasse","role":"lukija"}]}]`)[0]
	if got, want := record.Writers(), []string{"Edgar Allan Poe"}; !reflect.DeepEqual(got, want) {
		t.Errorf("writers = %v, want %v", got, want)
	}
}

func TestAWriterRoleHidesPeopleWithNoRole(t *testing.T) {
	record := recordsFrom(t, `[{"title":"x","nonPresenterAuthors":[
		{"name":"Kafka, Franz"},
		{"name":"Berkoff, Steven","role":"kirjoittaja"}]}]`)[0]
	if got, want := record.Writers(), []string{"Steven Berkoff"}; !reflect.DeepEqual(got, want) {
		t.Errorf("writers = %v, want %v", got, want)
	}
}

func TestTheOriginalTitleSuffixIsCutOnlyAtTheEnd(t *testing.T) {
	for uniform, want := range map[string]string{
		"Nineteen eighty-four, suomi":       "Nineteen eighty-four",
		"1984. Suomi":                       "1984",
		"Prestuplenije i nakazanije. suomi": "Prestuplenije i nakazanije",
		"Metamorphosis. Suomi":              "Metamorphosis",
		"Valikoima kertomuksia":             "Valikoima kertomuksia",
		"Suomi 1917":                        "Suomi 1917",
		"Into Suomi Station":                "Into Suomi Station",
		"Martians, go home, suomi (Marsilaiset, menkää kotiin!)": "Martians, go home",
		"Holzfällen : eine Erregung":                             "Holzfällen: eine Erregung",
		"White line fever : the autobiography":                   "White line fever: the autobiography",
	} {
		records := recordsFrom(t, `[{"title":"x","uniformTitles":["`+uniform+`"]}]`)
		if got := finna.OriginalTitleAmong(records); got != want {
			t.Errorf("%q: original title = %q, want %q", uniform, got, want)
		}
	}
}

func TestTheEditionCarriesWhatTheRecordKnows(t *testing.T) {
	record := recordsFrom(t, `[{"id":"helmet.1","title":"Hobitti","year":"2012","publishers":["WSOY"],
		"isbns":["9789510505830 (sid.)","9789511390053"],"languages":["fin"],"formats":[{"value":"0/Book/"},{"value":"1/Book/Book/"}]}]`)[0]
	want := reading.BookEdition{
		Title: "Hobitti", Publisher: "WSOY", Year: "2012", ISBN: "9789510505830",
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

func TestARecordIsFoundByEitherLengthOfItsISBN(t *testing.T) {
	for listed, want := range map[string]bool{"951-0-18321-0": true, "978-951-0-18321-2 (sid.)": true, "951-0-02911-4": false, "": false} {
		if got := (finna.Record{ISBNs: []string{listed}}).HasISBN("9789510183212"); got != want {
			t.Errorf("%q = %v, want %v", listed, got, want)
		}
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

func TestAWriterIsNotTheirOwnTranslator(t *testing.T) {
	record := recordsFrom(t, `[{"title":"Muodonmuutos","isbns":["978-951-877-741-3"],"nonPresenterAuthors":[
		{"name":"Kafka, Franz","role":"kirjoittaja, kääntäjä"},
		{"name":"Kafka, Franz"},
		{"name":"Peromies, Aarno","role":"kääntäjä"}]}]`)[0]
	if got := record.Edition().Translators; !reflect.DeepEqual(got, []string{"Aarno Peromies"}) {
		t.Errorf("translators = %v", got)
	}
	if got := record.Writers(); !reflect.DeepEqual(got, []string{"Franz Kafka"}) {
		t.Errorf("writers = %v", got)
	}
}

func TestNoRecordHasABlankISBN(t *testing.T) {
	if (finna.Record{ISBNs: []string{"sid."}}).HasISBN("") {
		t.Error("an unreadable isbn is taken for a blank one")
	}
}

func TestARecordIsFetchedAgainByItsID(t *testing.T) {
	var asked *http.Request
	client := finnaServer(t, func(r *http.Request) { asked = r })
	found, err := client.Record(context.Background(), "b")
	if err != nil {
		t.Fatal(err)
	}
	if found.ID != "b" || found.Title != "Toinen" {
		t.Errorf("record = %+v", found)
	}
	if asked.URL.Path != "/v1/record" || asked.URL.Query().Get("id") != "b" || !strings.Contains(asked.URL.RawQuery, "field%5B%5D=nonPresenterAuthors") {
		t.Errorf("asked %s", asked.URL)
	}
}

func TestARecordFinnaNoLongerHasIsNotFound(t *testing.T) {
	client := finnaServer(t, nil)
	if _, err := client.Record(context.Background(), "gone"); !errors.Is(err, finna.ErrNoRecord) {
		t.Errorf("err = %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNotFound) }))
	defer server.Close()
	missing := finna.NewClient()
	missing.BaseURL = server.URL
	if _, err := missing.Record(context.Background(), "gone"); !errors.Is(err, finna.ErrNoRecord) {
		t.Errorf("a 404: err = %v", err)
	}
	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusBadGateway) }))
	defer failing.Close()
	missing.BaseURL = failing.URL
	if _, err := missing.Record(context.Background(), "b"); err == nil || errors.Is(err, finna.ErrNoRecord) {
		t.Errorf("a failing finna: err = %v", err)
	}
}

func TestASelectionTitledInFinnishIsNoOriginalTitleOfATranslation(t *testing.T) {
	for name, c := range map[string]struct {
		people string
		want   string
	}{
		"translated":     {`{"name":"Borges, Jorge Luis","role":"kirjoittaja"},{"name":"Partanen, Anu","role":"kääntäjä"}`, ""},
		"not translated": {`{"name":"Kivi, Aleksis","role":"kirjoittaja"}`, "Proosateokset"},
	} {
		t.Run(name, func(t *testing.T) {
			records := recordsFrom(t, `[{"title":"Kertomukset","languages":["fin"],"uniformTitles":["Proosateokset. Valikoima"],"nonPresenterAuthors":[`+c.people+`]}]`)
			if got := finna.OriginalTitleAmong(records); got != c.want {
				t.Errorf("original title = %q, want %q", got, c.want)
			}
		})
	}
}
