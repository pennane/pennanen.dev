package books_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/books"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/finna"
)

func TestSettledCredits(t *testing.T) {
	for _, c := range []struct {
		name    string
		authors []string
		main    string
		state   books.CreditsState
	}{
		{"one name", []string{"Franz Kafka"}, "Franz Kafka", books.CreditsSettled},
		{"one name written twice", []string{"Franz Kafka", "franz kafka"}, "Franz Kafka", books.CreditsSettled},
		{"several names", []string{"Eero Ahmavaara", "Edgar Allan Poe"}, "", books.CreditsUnclear},
		{"no name", nil, "", books.CreditsUnclear},
		{"a name without letters", []string{"!!!"}, "", books.CreditsUnclear},
	} {
		t.Run(c.name, func(t *testing.T) {
			want := reading.BookCredits{}
			if c.main != "" {
				want = reading.BookCredits{Main: c.main, SettledBy: reading.SettledByImport}
			}
			credits, state := books.SettledCredits(c.authors)
			if state != c.state || !reflect.DeepEqual(credits, want) {
				t.Errorf("got %+v, %s", credits, state)
			}
		})
	}
}

func TestCreditsFromWriters(t *testing.T) {
	for name, c := range map[string]struct {
		listed, writers []string
		main            string
	}{
		"the one listed name that wrote it":            {[]string{"Eero Ahmavaara", "Edgar Allan Poe"}, []string{"Edgar Allan Poe"}, "Edgar Allan Poe"},
		"role-less strangers beside the writer":        {[]string{"Eero Ahmavaara", "Edgar Allan Poe"}, []string{"Edgar Allan Poe", "Lars Svedberg"}, "Edgar Allan Poe"},
		"two listed names among the writers":           {[]string{"Juha Mannerkorpi", "Albert Camus"}, []string{"Albert Camus", "Juha Mannerkorpi"}, ""},
		"no listed name among the writers":             {[]string{"A. One", "B. Two"}, []string{"C. Three"}, ""},
		"no writers":                                   {[]string{"A. One", "B. Two"}, nil, ""},
		"initials":                                     {[]string{"J. A. Hollo", "Fedor Dostojevski"}, []string{"F. M. Dostojevski"}, "Fedor Dostojevski"},
		"initials that fit two listed names":           {[]string{"Juha Mannerkorpi", "Jukka Mannerkorpi"}, []string{"J. Mannerkorpi"}, ""},
		"another first name":                           {[]string{"Mihail Dostojevski", "J. A. Hollo"}, []string{"Fedor Dostojevski"}, ""},
		"the writer may be the name spelt another way": {[]string{"Juhani Konkka", "Fyodor Dostoevsky"}, []string{"Fjodor Dostojevski", "Juhani Konkka"}, ""},
		"case and accents":                             {[]string{"Eero Ahmavaara", "Emile Zola"}, []string{"ÉMILE ZOLA"}, "Emile Zola"},
	} {
		t.Run(name, func(t *testing.T) {
			credits, state := books.CreditsFromWriters(c.listed, c.writers)
			want, wantState := reading.BookCredits{}, books.CreditsUnclear
			if c.main != "" {
				want, wantState = reading.BookCredits{Main: c.main, SettledBy: reading.SettledByCatalogue}, books.CreditsSettled
			}
			if state != wantState || !reflect.DeepEqual(credits, want) {
				t.Errorf("got %+v, %s", credits, state)
			}
		})
	}
}

func TestCreditsFromARecordWithoutRolesNeedItsFirstPerson(t *testing.T) {
	for name, c := range map[string]struct {
		listed []string
		people string
		main   string
	}{
		"the writer first":                                       {[]string{"Eero Ahmavaara", "Edgar Allan Poe"}, `{"name":"Poe, Edgar Allan"},{"name":"Vuorisalo, Pauli"}`, "Edgar Allan Poe"},
		"only the translator recognised":                         {[]string{"Ovid", "Alpo Rönty"}, `{"name":"Publius Ovidius Naso"},{"name":"Rönty, Alpo"}`, ""},
		"a translator before them":                               {[]string{"Ovid", "Alpo Rönty"}, `{"name":"Toinen, Teppo","role":"kääntäjä"},{"name":"Rönty, Alpo"}`, ""},
		"a named writer anywhere":                                {[]string{"Eero Ahmavaara", "Edgar Allan Poe"}, `{"name":"Vuorisalo, Pauli"},{"name":"Poe, Edgar Allan","role":"kirjoittaja"}`, "Edgar Allan Poe"},
		"a listed person without a role beside the named writer": {[]string{"Janiss Garza", "Lemmy Kilmister"}, `{"name":"Kilmister, Lemmy"},{"name":"Garza, Janiss","role":"kirjoittaja"},{"name":"Parpola, Inka","role":"kääntäjä"}`, ""},
		"a listed translator beside the named writer":            {[]string{"Inka Parpola", "Janiss Garza"}, `{"name":"Kilmister, Lemmy"},{"name":"Garza, Janiss","role":"kirjoittaja"},{"name":"Parpola, Inka","role":"kääntäjä"}`, "Janiss Garza"},
	} {
		t.Run(name, func(t *testing.T) {
			var found finna.Record
			if err := json.Unmarshal([]byte(`{"nonPresenterAuthors":[`+c.people+`]}`), &found); err != nil {
				t.Fatal(err)
			}
			if credits, _ := books.CreditsFromRecord(c.listed, found); credits.Main != c.main {
				t.Errorf("main = %q, want %q", credits.Main, c.main)
			}
		})
	}
}
