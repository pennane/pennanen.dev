package books

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/rule"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/syncs"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
)

const (
	CountSeen           = "books-seen"
	CountAdded          = "books-added"
	CountChanged        = "books-changed"
	CountUnchanged      = "books-unchanged"
	CountHeld           = "books-held"
	CountMissing        = "books-missing"
	CountAuthorsUnclear = "authors-unclear"
)

var ErrNoRows = errors.New("this file has no books, so nothing was changed")

type Importer struct {
	Store *store.Store
	Today func() string
}

func (i *Importer) today() string {
	if i.Today != nil {
		return i.Today()
	}
	return time.Now().UTC().Format(time.DateOnly)
}

func (i *Importer) Import(ctx context.Context, p *syncs.Progress, site Site, rows []ShelvedBook) error {
	if len(rows) == 0 {
		return ErrNoRows
	}
	recorded, err := i.Recorded(ctx, site)
	if err != nil {
		return err
	}
	found := Recognise(rows, recorded.known)
	report := importReport{counts: map[string]int{CountSeen: len(rows)}}
	if err := i.Store.WriteBooks(ctx, func(w *store.BookWriter) error {
		held := []store.HeldRow{}
		for n, row := range rows {
			switch found[n].Outcome {
			case New:
				written, err := recorded.LogAsNew(ctx, w, row)
				if err != nil {
					return fmt.Errorf("%s: %w", row.Title, err)
				}
				report.add(row, written)
			case Same:
				written, err := recorded.MoveOnto(ctx, w, row, found[n].ItemID)
				if err != nil {
					return fmt.Errorf("%s: %w", row.Title, err)
				}
				report.add(row, written)
			case Swapped, Ambiguous:
				kept, err := heldBecause(row, found[n], recorded.today)
				if err != nil {
					return fmt.Errorf("%s: %w", row.Title, err)
				}
				held = append(held, kept)
			}
		}
		report.counts[CountHeld] = len(held)
		return w.ReplaceHeldRows(ctx, site.Row, held)
	}); err != nil {
		return err
	}
	report.addMissing(recorded.known, found)
	report.tell(p)
	p.ChangedData()
	return i.Propose(context.WithoutCancel(ctx))
}

func (i *Importer) Propose(ctx context.Context) error {
	for _, proposer := range []rule.Proposer{ShelfProposer, AuthorProposer} {
		if err := i.Store.Propose(ctx, proposer.Source); err != nil {
			return fmt.Errorf("the books are saved, but their statuses are not, so import the file again: %w", err)
		}
	}
	return nil
}

func heldBecause(row ShelvedBook, found Recognised, heldOn string) (store.HeldRow, error) {
	encoded, err := json.Marshal(row)
	reason := store.FitsSeveral
	if found.Outcome == Swapped {
		reason = store.ProbableSwap
	}
	return store.HeldRow{Row: encoded, Reason: reason, Candidates: found.Candidates, HeldOn: heldOn}, err
}

type importReport struct {
	counts   map[string]int
	problems []string
}

func (r *importReport) add(row ShelvedBook, written Written) {
	r.counts[countOf[written.Row]]++
	if written.Credits == CreditsUnclear {
		r.counts[CountAuthorsUnclear]++
	}
	r.problems = append(r.problems, written.Problems(row)...)
}

func (written Written) Problems(row ShelvedBook) []string {
	problems := []string{}
	if written.Credits == CreditsUnclear && written.dismissal != store.Dismissed {
		problems = append(problems, unclearAuthors(row))
	}
	switch written.apsStatus.fate {
	case apsStatusReplaced:
		problems = append(problems, fmt.Sprintf("%s: %s, chosen in the log, gave way to %s from the book site", row.Title, written.apsStatus.chosen, written.apsStatus.onTheSite))
	case apsStatusHolds:
		problems = append(problems, fmt.Sprintf("%s: moved to %s on the book site, but %s was chosen in the log later the same day and stays", row.Title, written.apsStatus.onTheSite, written.apsStatus.chosen))
	}
	if written.Edition == apsEditionReplaced {
		problems = append(problems, fmt.Sprintf("%s: its edition changed on the book site, so the one chosen in the log gave way", row.Title))
	}
	return problems
}

var countOf = map[rowChange]string{rowAdded: CountAdded, rowChanged: CountChanged, rowUnchanged: CountUnchanged}

func unclearAuthors(row ShelvedBook) string {
	if len(row.Authors) == 0 {
		return fmt.Sprintf("%s: the file names no author", row.Title)
	}
	return fmt.Sprintf("%s: which is the main author, %s?", row.Title, strings.Join(row.Authors, " or "))
}

func (r *importReport) addMissing(known []store.KnownBook, found []Recognised) {
	inTheFile := map[int64]struct{}{}
	for _, recognised := range found {
		switch recognised.Outcome {
		case Same:
			inTheFile[recognised.ItemID] = struct{}{}
		case Ambiguous:
			for _, itemID := range recognised.Candidates {
				inTheFile[itemID] = struct{}{}
			}
		}
	}
	for _, book := range known {
		if _, present := inTheFile[book.ItemID]; present || len(book.Rows) == 0 {
			continue
		}
		r.counts[CountMissing]++
		if book.Dismissal != store.Dismissed {
			r.problems = append(r.problems, fmt.Sprintf("%s: missing from the file, kept as it was", book.Title))
		}
	}
}

func (r *importReport) tell(p *syncs.Progress) {
	for _, count := range []string{CountSeen, CountAdded, CountChanged, CountUnchanged, CountHeld, CountMissing, CountAuthorsUnclear} {
		p.Add(count, r.counts[count])
	}
	for _, problem := range r.problems {
		p.Problem("%s", problem)
	}
}
