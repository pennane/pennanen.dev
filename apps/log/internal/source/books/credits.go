package books

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
)

type CreditsState string

const (
	CreditsSettled CreditsState = "settled"
	CreditsUnclear CreditsState = "unclear"
)

func SettledCredits(authors []string) (reading.BookCredits, CreditsState) {
	named := map[string]struct{}{}
	for _, name := range authors {
		named[reading.Normalized(name)] = struct{}{}
	}
	if _, unreadable := named[""]; unreadable || len(named) != 1 {
		return reading.BookCredits{}, CreditsUnclear
	}
	return reading.BookCredits{Main: authors[0], SettledBy: reading.SettledByImport}, CreditsSettled
}

func isSettledBeyondTheImport(credits reading.BookCredits) bool {
	return credits.SettledBy != reading.SettledByImport
}

func settleCredits(ctx context.Context, w *store.BookWriter, bookID int64, authors, authorsLastTime []string) (CreditsState, rowChange, error) {
	standing, err := w.CreditsOfTheWork(ctx, bookID)
	if err != nil {
		return "", "", err
	}
	if slices.ContainsFunc(standing, isSettledBeyondTheImport) {
		return CreditsSettled, rowUnchanged, nil
	}
	credits, state := SettledCredits(authors)
	if state == CreditsUnclear || (len(standing) > 0 && slices.Equal(authors, authorsLastTime)) {
		return state, rowUnchanged, nil
	}
	return state, rowChanged, w.SetCredits(ctx, bookID, credits)
}

func CreditsFromWriters(listed, writers []string) (reading.BookCredits, CreditsState) {
	listed, writers = eachPersonOnce(listed), eachPersonOnce(writers)
	matching, others := split(listed, func(name string) bool { return matchesAnyOf(writers, name) })
	if len(matching) != 1 {
		return reading.BookCredits{}, CreditsUnclear
	}
	_, strangers := split(writers, func(writer string) bool { return isTheSamePerson(writer, matching[0]) })
	for _, stranger := range strangers {
		if slices.ContainsFunc(others, func(other string) bool { return mayBeSpeltAnotherWay(stranger, other) }) {
			return reading.BookCredits{}, CreditsUnclear
		}
	}
	return reading.BookCredits{Main: matching[0], SettledBy: reading.SettledByCatalogue}, CreditsSettled
}

func eachPersonOnce(names []string) []string {
	once := []string{}
	for _, name := range names {
		person := reading.Normalized(name)
		if person != "" && !slices.ContainsFunc(once, func(other string) bool { return reading.Normalized(other) == person }) {
			once = append(once, name)
		}
	}
	return once
}

func split(names []string, belongs func(string) bool) (belonging, rest []string) {
	for _, name := range names {
		if belongs(name) {
			belonging = append(belonging, name)
		} else {
			rest = append(rest, name)
		}
	}
	return belonging, rest
}

func matchesAnyOf(writers []string, name string) bool {
	return slices.ContainsFunc(writers, func(writer string) bool { return isTheSamePerson(writer, name) })
}

func isTheSamePerson(a, b string) bool {
	one, other := strings.Fields(reading.Normalized(a)), strings.Fields(reading.Normalized(b))
	if slices.Equal(one, other) {
		return len(one) > 0
	}
	if len(one) < 2 || len(other) < 2 || one[len(one)-1] != other[len(other)-1] {
		return false
	}
	for i := range min(len(one), len(other)) - 1 {
		if !isTheSameGivenName(one[i], other[i]) {
			return false
		}
	}
	return true
}

func isTheSameGivenName(a, b string) bool {
	return a == b || isTheInitialOf(a, b) || isTheInitialOf(b, a)
}

func isTheInitialOf(initial, name string) bool {
	return utf8.RuneCountInString(initial) == 1 && strings.HasPrefix(name, initial)
}

func mayBeSpeltAnotherWay(a, b string) bool {
	one, other := strings.Fields(reading.Normalized(a)), strings.Fields(reading.Normalized(b))
	return initialOf(one[0]) == initialOf(other[0]) || initialOf(one[len(one)-1]) == initialOf(other[len(other)-1])
}

func initialOf(word string) rune {
	first, _ := utf8.DecodeRuneInString(word)
	return first
}

var settlersBestFirst = []reading.SettledBy{reading.SettledByAP, reading.SettledByCatalogue, reading.SettledByImport}

func agreeOnCredits(ctx context.Context, w *store.BookWriter, workID int64) error {
	versions, err := w.CreditsOfVersions(ctx, workID)
	if err != nil {
		return err
	}
	for _, settler := range settlersBestFirst {
		at := slices.IndexFunc(versions, func(v store.VersionCredits) bool { return v.Credits != nil && v.Credits.SettledBy == settler })
		if at < 0 {
			continue
		}
		best := versions[at]
		if slices.ContainsFunc(versions, func(v store.VersionCredits) bool { return !reflect.DeepEqual(v.Credits, best.Credits) }) {
			return w.SetCredits(ctx, best.BookID, *best.Credits)
		}
		return nil
	}
	return nil
}
