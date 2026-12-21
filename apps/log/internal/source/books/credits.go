package books

import (
	"context"
	"slices"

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
