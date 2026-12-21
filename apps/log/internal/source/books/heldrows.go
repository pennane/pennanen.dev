package books

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
)

func (i *Importer) SettleAsSameEntry(ctx context.Context, site Site, held store.HeldRow, itemID int64) ([]string, error) {
	return i.settleHeld(ctx, site, held, func(w *store.BookWriter, recorded *Recorded, row ShelvedBook) (Written, error) {
		written, err := recorded.MoveOnto(ctx, w, row, itemID)
		if err != nil {
			return written, err
		}
		return written, w.StopOfferingBookToOtherRows(ctx, held.ID, itemID)
	})
}

func (i *Importer) SettleAsAnotherVersion(ctx context.Context, site Site, held store.HeldRow) ([]string, error) {
	return i.settleHeld(ctx, site, held, func(w *store.BookWriter, recorded *Recorded, row ShelvedBook) (Written, error) {
		return recorded.LogAsNew(ctx, w, row)
	})
}

func (i *Importer) settleHeld(ctx context.Context, site Site, held store.HeldRow, settle func(*store.BookWriter, *Recorded, ShelvedBook) (Written, error)) ([]string, error) {
	row, err := rowHeldIn(held)
	if err != nil {
		return nil, err
	}
	recorded, err := i.Recorded(ctx, site)
	if err != nil {
		return nil, err
	}
	var written Written
	if err := i.Store.WriteBooks(ctx, func(w *store.BookWriter) error {
		var err error
		if written, err = settle(w, recorded.OnDay(held.HeldOn), row); err != nil {
			return err
		}
		return w.RemoveHeldRow(ctx, held.ID)
	}); err != nil {
		return nil, err
	}
	return written.Problems(row), nil
}

func rowHeldIn(held store.HeldRow) (ShelvedBook, error) {
	var row ShelvedBook
	if err := json.Unmarshal(held.Row, &row); err != nil {
		return row, fmt.Errorf("held row %d: %w", held.ID, err)
	}
	return row, nil
}

type heldSwap struct {
	held      store.HeldRow
	site      Site
	row       ShelvedBook
	candidate store.KnownBook
}

func (r *factsRun) heldSwaps(ctx context.Context, lib *library) ([]heldSwap, error) {
	held, err := r.Store.HeldRows(ctx)
	if err != nil {
		return nil, err
	}
	swaps := []heldSwap{}
	for _, h := range held {
		at := slices.IndexFunc(r.Sites, func(site Site) bool { return site.Row == h.RowSource })
		if at < 0 || h.Reason != store.ProbableSwap || len(h.Candidates) != 1 {
			continue
		}
		candidate, kept := lib.book(h.Candidates[0])
		if !kept || candidate.Format == reading.FormatTheatre || !hasARowOf(h.RowSource, candidate) {
			continue
		}
		edition, err := r.apsEdition(ctx, lib, candidate, h.HeldOn)
		if err != nil {
			return nil, err
		}
		if edition == newerThanTheRow {
			continue
		}
		row, err := rowHeldIn(h)
		if err != nil {
			return nil, err
		}
		swaps = append(swaps, heldSwap{held: h, site: r.Sites[at], row: row, candidate: candidate})
	}
	return swaps, nil
}

type editionAge string

const (
	olderThanTheRow editionAge = "older-than-the-row"
	newerThanTheRow editionAge = "newer-than-the-row"
)

func (f *Facts) apsEdition(ctx context.Context, lib *library, book store.KnownBook, heldOn string) (editionAge, error) {
	edition, chosen := lib.editions[book.Key.String()]
	if !chosen || edition.ChosenOn == reading.EditionFromBookSite {
		return olderThanTheRow, nil
	}
	changedAt, err := f.Store.ClaimChangedAt(ctx, record.Identity{Source: record.SourceBookEdition, ExternalID: book.Key.String()})
	if err != nil || changedAt < heldOn {
		return olderThanTheRow, err
	}
	return newerThanTheRow, nil
}

func hasARowOf(rowSource string, book store.KnownBook) bool {
	return slices.ContainsFunc(book.Rows, func(row record.Identity) bool { return row.Source == rowSource })
}

func (r *factsRun) settleHeldSwaps(ctx context.Context, answers *wikidataAnswers) (int, error) {
	release := r.Store.HoldBooks()
	defer release()
	lib, err := r.library(ctx)
	if err != nil {
		return 0, err
	}
	swaps, err := r.heldSwaps(ctx, lib)
	if err != nil {
		return 0, err
	}
	importer := &Importer{Store: r.Store}
	settled := 0
	for _, swap := range swaps {
		if !lib.isTheSameWork(swap, answers) {
			continue
		}
		problems, err := importer.SettleAsSameEntry(ctx, swap.site, swap.held, swap.candidate.ItemID)
		if err != nil {
			r.progress.Problem("%s: %v", swap.row.Title, err)
			continue
		}
		settled++
		for _, problem := range problems {
			r.progress.Problem("%s", problem)
		}
	}
	if settled == 0 {
		return 0, nil
	}
	r.progress.Add(CountSwapsSettled, settled)
	r.progress.ChangedData()
	if err := importer.Propose(context.WithoutCancel(ctx)); err != nil {
		r.progress.Problem("%v", err)
	}
	return settled, nil
}

func (l *library) isTheSameWork(swap heldSwap, answers *wikidataAnswers) bool {
	work, known := matchable(l.works, swap.candidate.WorkID)
	if !known || work.Standing != store.MatchMade {
		return false
	}
	found, isOne := theOnlyOne(titled(swap.row.Title, l.worksByTheWriterOf(swap.candidate, answers)))
	return isOne && found.ID == work.MatchedTo
}
