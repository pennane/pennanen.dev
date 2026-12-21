package books

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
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
				kept, err := heldBecause(row, found[n])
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

func heldBecause(row ShelvedBook, found Recognised) (store.HeldRow, error) {
	encoded, err := json.Marshal(row)
	reason := store.FitsSeveral
	if found.Outcome == Swapped {
		reason = store.ProbableSwap
	}
	return store.HeldRow{Row: encoded, Reason: reason, Candidates: found.Candidates}, err
}

type importReport struct {
	counts   map[string]int
	problems []string
}

func (r *importReport) add(row ShelvedBook, written Written) {
	r.counts[countOf[written.Row]]++
	if written.Credits == CreditsUnclear {
		r.counts[CountAuthorsUnclear]++
		r.problems = append(r.problems, unclearAuthors(row))
	}
	if written.Edition == apsEditionReplaced {
		r.problems = append(r.problems, fmt.Sprintf("%s: its edition changed on the book site, so the one chosen in the log gave way", row.Title))
	}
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
		r.problems = append(r.problems, fmt.Sprintf("%s: missing from the file, kept as it was", book.Title))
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

type Recorded struct {
	site     Site
	today    string
	known    []store.KnownBook
	takes    map[string]json.RawMessage
	rows     map[string]json.RawMessage
	editions map[string]json.RawMessage
}

func (i *Importer) Recorded(ctx context.Context, site Site) (*Recorded, error) {
	recorded := &Recorded{site: site, today: i.today()}
	var err error
	if recorded.known, err = i.Store.KnownBooks(ctx, site.Row); err != nil {
		return nil, err
	}
	if recorded.rows, err = i.Store.RecordedClaims(ctx, site.Row); err != nil {
		return nil, err
	}
	if recorded.takes, err = i.Store.RecordedClaims(ctx, site.Take); err != nil {
		return nil, err
	}
	if recorded.editions, err = i.Store.RecordedClaims(ctx, record.SourceBookEdition); err != nil {
		return nil, err
	}
	return recorded, nil
}

type rowChange string

const (
	rowAdded     rowChange = "added"
	rowChanged   rowChange = "changed"
	rowUnchanged rowChange = "unchanged"
)

type editionFate string

const (
	editionKept        editionFate = "kept"
	siteEditionChosen  editionFate = "site-edition-chosen"
	apsEditionReplaced editionFate = "aps-edition-replaced"
)

type Written struct {
	Row     rowChange
	Edition editionFate
	Credits CreditsState
}

func (r *Recorded) LogAsNew(ctx context.Context, w *store.BookWriter, row ShelvedBook) (Written, error) {
	key := r.mintedRow()
	if err := w.PutClaim(ctx, key, siteRowOf(row)); err != nil {
		return Written{}, err
	}
	written, err := r.writeAround(ctx, w, row, key, store.KnownBook{Key: key})
	written.Row = rowAdded
	return written, err
}

func (r *Recorded) MoveOnto(ctx context.Context, w *store.BookWriter, row ShelvedBook, itemID int64) (Written, error) {
	at := slices.IndexFunc(r.known, func(book store.KnownBook) bool { return book.ItemID == itemID })
	if at < 0 {
		return Written{}, fmt.Errorf("%w: book %d", store.ErrNotFound, itemID)
	}
	book := r.known[at]
	if len(book.Rows) == 0 {
		return r.writeFirstRowOf(ctx, w, row, book)
	}
	newest := book.Rows[len(book.Rows)-1]
	saidNow := siteRowOf(row)
	same, err := isWhatWasRecorded(saidNow, r.rows[newest.ExternalID])
	if err != nil {
		return Written{}, err
	}
	fate, err := r.settleEdition(ctx, w, row, book)
	if err != nil {
		return Written{}, err
	}
	if !same {
		if err := w.PutClaim(ctx, newest, saidNow); err != nil {
			return Written{}, err
		}
	}
	written, err := r.writeAround(ctx, w, row, newest, book)
	if !same {
		written.Row = rowChanged
	}
	written.Edition = fate
	return written, err
}

func (r *Recorded) writeFirstRowOf(ctx context.Context, w *store.BookWriter, row ShelvedBook, book store.KnownBook) (Written, error) {
	key := r.mintedRow()
	if err := w.PutClaimAbout(ctx, key, book.Key, siteRowOf(row)); err != nil {
		return Written{}, err
	}
	written, err := r.writeAround(ctx, w, row, key, book)
	written.Row = rowChanged
	return written, err
}

func (r *Recorded) mintedRow() record.Identity {
	return record.Identity{Source: r.site.Row, ExternalID: uuid.NewString()}
}

func (r *Recorded) writeAround(ctx context.Context, w *store.BookWriter, row ShelvedBook, rowKey record.Identity, book store.KnownBook) (Written, error) {
	written := Written{Row: rowUnchanged, Edition: editionKept}
	bookID, err := w.ItemOf(ctx, rowKey)
	if err != nil {
		return written, err
	}
	takeChange, err := r.writeTake(ctx, w, row, rowKey)
	if err != nil {
		return written, err
	}
	workChange, err := giveItAWork(ctx, w, row, book)
	if err != nil {
		return written, err
	}
	credits, creditsChange, err := settleCredits(ctx, w, bookID, row.Authors, book.RowAuthors)
	if err != nil {
		return written, err
	}
	written.Credits = credits
	if slices.Contains([]rowChange{takeChange, workChange, creditsChange}, rowChanged) {
		written.Row = rowChanged
	}
	return written, nil
}

func (r *Recorded) writeTake(ctx context.Context, w *store.BookWriter, row ShelvedBook, rowKey record.Identity) (rowChange, error) {
	stored, isKnown := r.takes[rowKey.String()]
	since := firstDated(row)
	if isKnown {
		var before reading.BookSiteTake
		if err := json.Unmarshal(stored, &before); err != nil {
			return "", fmt.Errorf("the take of %s: %w", rowKey, err)
		}
		since = before.ShelfSince
		if before.Shelf != row.Shelf {
			since = r.today
		}
	}
	take := reading.BookSiteTake{Shelf: row.Shelf, ShelfSince: since, Rating: row.Rating, Review: row.Review, LastRead: row.LastRead, DateAdded: row.DateAdded}
	same, err := isWhatWasRecorded(take, stored)
	if err != nil || same {
		return rowUnchanged, err
	}
	return rowChanged, w.PutClaim(ctx, record.Identity{Source: r.site.Take, ExternalID: rowKey.String()}, take)
}

func firstDated(row ShelvedBook) string {
	if row.LastRead != "" {
		return row.LastRead
	}
	return row.DateAdded
}

func giveItAWork(ctx context.Context, w *store.BookWriter, row ShelvedBook, book store.KnownBook) (rowChange, error) {
	if book.WorkID != 0 {
		return rowUnchanged, nil
	}
	work := record.Identity{Source: record.SourceBookWork, ExternalID: uuid.NewString()}
	if err := w.PutClaim(ctx, work, reading.BookWork{Title: row.Title}); err != nil {
		return "", err
	}
	version := record.Identity{Source: record.SourceBookVersion, ExternalID: book.Key.String()}
	return rowChanged, w.PutClaim(ctx, version, reading.BookVersion{Work: work.String()})
}

func (r *Recorded) settleEdition(ctx context.Context, w *store.BookWriter, row ShelvedBook, book store.KnownBook) (editionFate, error) {
	if row.ISBN == book.RowISBN && row.Title == book.RowTitle && row.Format == book.RowFormat {
		return editionKept, nil
	}
	fate := siteEditionChosen
	if stored, isChosen := r.editions[book.Key.String()]; isChosen {
		var chosen reading.BookEdition
		if err := json.Unmarshal(stored, &chosen); err != nil {
			return "", fmt.Errorf("the edition of %s: %w", book.Key, err)
		}
		if row.ISBN == chosen.ISBN && row.Title == chosen.Title && row.Format == chosen.Format {
			return editionKept, nil
		}
		if chosen.ChosenOn != reading.EditionFromBookSite {
			fate = apsEditionReplaced
		}
	}
	return fate, w.ChooseEdition(ctx, book.ItemID, reading.BookEdition{
		Title: row.Title, Translators: row.Translators, ISBN: row.ISBN, Format: row.Format, ChosenOn: reading.EditionFromBookSite,
	})
}

func siteRowOf(row ShelvedBook) reading.BookSiteRow {
	return reading.BookSiteRow{Title: row.Title, ISBN: row.ISBN, Format: row.Format, Authors: row.Authors, Translators: row.Translators}
}

func isWhatWasRecorded(claim any, recorded json.RawMessage) (bool, error) {
	encoded, err := json.Marshal(claim)
	return bytes.Equal(encoded, recorded), err
}
