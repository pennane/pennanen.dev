package books

import (
	"context"
	"slices"

	"github.com/pennane/pennanen.dev/apps/log/internal/store"
)

type UnclearBook struct {
	ItemID int64    `json:"itemId"`
	Title  string   `json:"title"`
	Names  []string `json:"names"`
}

func (i *Importer) UnclearAuthors(ctx context.Context, site Site) ([]UnclearBook, error) {
	known, err := i.Store.KnownBooks(ctx, site.Row)
	if err != nil {
		return nil, err
	}
	unclear := []UnclearBook{}
	for _, book := range known {
		if len(book.Rows) == 0 || book.Dismissal == store.Dismissed {
			continue
		}
		if _, state := SettledCredits(book.RowAuthors); state != CreditsUnclear {
			continue
		}
		standing, err := i.Store.CreditsOfTheWork(ctx, book.ItemID)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(standing, isSettledBeyondTheImport) {
			continue
		}
		unclear = append(unclear, UnclearBook{ItemID: book.ItemID, Title: book.Title, Names: append([]string{}, book.RowAuthors...)})
	}
	return unclear, nil
}
