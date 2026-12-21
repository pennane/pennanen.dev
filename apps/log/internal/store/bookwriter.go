package store

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/take"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

type BookWriter struct {
	store *Store
	tx    *sql.Tx
}

func (s *Store) WriteBooks(ctx context.Context, work func(w *BookWriter) error) error {
	return s.inTx(ctx, func(tx *sql.Tx) error { return work(&BookWriter{store: s, tx: tx}) })
}

func (s *Store) ChooseEdition(ctx context.Context, bookID int64, edition reading.BookEdition) error {
	return s.WriteBooks(ctx, func(w *BookWriter) error { return w.ChooseEdition(ctx, bookID, edition) })
}

func (s *Store) SetCredits(ctx context.Context, bookID int64, credits reading.BookCredits) error {
	return s.WriteBooks(ctx, func(w *BookWriter) error { return w.SetCredits(ctx, bookID, credits) })
}

func (w *BookWriter) PutClaim(ctx context.Context, id record.Identity, data any) error {
	return w.store.putClaim(ctx, w.tx, id, data)
}

func (w *BookWriter) PutClaimAbout(ctx context.Context, id, about record.Identity, data any) error {
	return w.store.putClaimAbout(ctx, w.tx, id, about, data)
}

func (w *BookWriter) ItemOf(ctx context.Context, id record.Identity) (int64, error) {
	return w.store.itemOf(ctx, w.tx, id)
}

type StandingStatus struct {
	Status    string
	DecidedBy string
	DecidedAt string
}

func (w *BookWriter) StatusOf(ctx context.Context, itemID int64) (StandingStatus, error) {
	var standing StandingStatus
	err := w.tx.QueryRowContext(ctx, `SELECT status, decided_by, coalesce(decided_at, '') FROM entry_status WHERE item_id = ?`, itemID).
		Scan(&standing.Status, &standing.DecidedBy, &standing.DecidedAt)
	if isNoRows(err) {
		return StandingStatus{Status: kind.Untriaged, DecidedBy: take.Nobody}, nil
	}
	return standing, err
}

func (w *BookWriter) ChooseEdition(ctx context.Context, bookID int64, edition reading.BookEdition) error {
	key, err := w.keyOfABook(ctx, bookID)
	if err != nil {
		return err
	}
	chosen := identityOf(record.SourceBookEdition, key.String())
	if err := w.store.takeOffTheItem(ctx, w.tx, []record.Identity{chosen}); err != nil {
		return err
	}
	return w.PutClaim(ctx, chosen, edition)
}

func (w *BookWriter) SetCredits(ctx context.Context, bookID int64, credits reading.BookCredits) error {
	if reading.Normalized(credits.Main) == "" {
		return fmt.Errorf("%w: a book's credits need a main author", ErrInvalid)
	}
	versions, err := w.everyVersionBeside(ctx, bookID)
	if err != nil {
		return err
	}
	for _, name := range append([]string{credits.Main}, credits.With...) {
		if err := w.knowAuthor(ctx, name); err != nil {
			return err
		}
	}
	for _, key := range versions {
		if err := w.PutClaim(ctx, identityOf(record.SourceBookCredits, key.String()), credits); err != nil {
			return err
		}
	}
	return nil
}

func (w *BookWriter) CreditsOfTheWork(ctx context.Context, bookID int64) ([]reading.BookCredits, error) {
	versions, err := w.everyVersionBeside(ctx, bookID)
	if err != nil {
		return nil, err
	}
	standing := []reading.BookCredits{}
	for _, key := range versions {
		var credits reading.BookCredits
		found, err := storedData(ctx, w.tx, identityOf(record.SourceBookCredits, key.String()), &credits)
		if err != nil {
			return nil, err
		}
		if found == present {
			standing = append(standing, credits)
		}
	}
	return standing, nil
}

func (w *BookWriter) knowAuthor(ctx context.Context, name string) error {
	id := identityOf(record.SourceAuthorName, reading.Normalized(name))
	if id.ExternalID == "" {
		return nil
	}
	var asWritten reading.AuthorName
	if found, err := storedData(ctx, w.tx, id, &asWritten); err != nil || found == present {
		return err
	}
	return w.PutClaim(ctx, id, reading.AuthorName{Name: name})
}

func (w *BookWriter) everyVersionBeside(ctx context.Context, bookID int64) ([]record.Identity, error) {
	key, err := w.keyOfABook(ctx, bookID)
	if err != nil {
		return nil, err
	}
	works, err := w.store.worksOf(ctx, w.tx, bookID)
	if err != nil || len(works) == 0 {
		return []record.Identity{key}, err
	}
	versions, err := w.store.versionsLoggedThenOldestFirst(ctx, w.tx, works[0])
	if err != nil {
		return nil, err
	}
	keys := make([]record.Identity, len(versions))
	for i, version := range versions {
		if keys[i], err = w.store.keyOf(ctx, w.tx, version); err != nil {
			return nil, err
		}
	}
	return keys, nil
}

func (w *BookWriter) keyOfABook(ctx context.Context, itemID int64) (record.Identity, error) {
	k, err := lookupKind(ctx, w.tx, itemID)
	if err != nil {
		return record.Identity{}, err
	}
	if k.Name != kind.Book {
		return record.Identity{}, fmt.Errorf("%w: item %d is a %s, not a book", ErrInvalid, itemID, k.Name)
	}
	return w.store.keyOf(ctx, w.tx, itemID)
}
