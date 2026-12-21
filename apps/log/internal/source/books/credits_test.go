package books_test

import (
	"reflect"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/books"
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
