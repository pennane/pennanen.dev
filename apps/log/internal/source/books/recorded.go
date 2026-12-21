package books

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/rule"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
)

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

type shelfMove string

const (
	shelfFirstSeen shelfMove = "first-seen"
	shelfMoved     shelfMove = "moved"
	shelfStayed    shelfMove = "stayed"
)

type apsStatusFate string

const (
	apsStatusUntouched apsStatusFate = "untouched"
	apsStatusReplaced  apsStatusFate = "replaced"
	apsStatusHolds     apsStatusFate = "holds"
)

type apsStatus struct {
	fate      apsStatusFate
	chosen    string
	onTheSite string
}

type Written struct {
	Row       rowChange
	Edition   editionFate
	Credits   CreditsState
	apsStatus apsStatus
	dismissal store.DismissalChange
}

func (r *Recorded) OnDay(day string) *Recorded {
	onThatDay := *r
	onThatDay.today = day
	return &onThatDay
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
	written := Written{Row: rowUnchanged, Edition: editionKept, dismissal: book.Dismissal}
	bookID, err := w.ItemOf(ctx, rowKey)
	if err != nil {
		return written, err
	}
	take, move, err := r.takeOf(row, rowKey)
	if err != nil {
		return written, err
	}
	takeChange, err := r.writeTake(ctx, w, take, rowKey)
	if err != nil {
		return written, err
	}
	if written.apsStatus, err = whatBecomesOfApsStatus(ctx, w, bookID, take, move); err != nil {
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

func (r *Recorded) takeOf(row ShelvedBook, rowKey record.Identity) (reading.BookSiteTake, shelfMove, error) {
	take := reading.BookSiteTake{Shelf: row.Shelf, ShelfSince: firstDated(row), Rating: row.Rating, Review: row.Review, LastRead: row.LastRead, DateAdded: row.DateAdded}
	stored, isKnown := r.takes[rowKey.String()]
	if !isKnown {
		return take, shelfFirstSeen, nil
	}
	var before reading.BookSiteTake
	if err := json.Unmarshal(stored, &before); err != nil {
		return take, "", fmt.Errorf("the take of %s: %w", rowKey, err)
	}
	if before.Shelf != row.Shelf {
		take.ShelfSince = r.today
		return take, shelfMoved, nil
	}
	take.ShelfSince = before.ShelfSince
	return take, shelfStayed, nil
}

func whatBecomesOfApsStatus(ctx context.Context, w *store.BookWriter, bookID int64, take reading.BookSiteTake, move shelfMove) (apsStatus, error) {
	untouched := apsStatus{fate: apsStatusUntouched}
	onTheSite, says := statusOfShelf[take.Shelf]
	if move == shelfStayed || !says {
		return untouched, nil
	}
	standing, err := w.StatusOf(ctx, bookID)
	if err != nil || standing.DecidedBy != record.SourceAP || standing.Status == onTheSite {
		return untouched, err
	}
	met := apsStatus{fate: apsStatusHolds, chosen: standing.Status, onTheSite: onTheSite}
	if rule.Normalized(take.ShelfSince) > standing.DecidedAt {
		met.fate = apsStatusReplaced
		return met, nil
	}
	if move == shelfFirstSeen {
		return untouched, nil
	}
	return met, nil
}

func (r *Recorded) writeTake(ctx context.Context, w *store.BookWriter, take reading.BookSiteTake, rowKey record.Identity) (rowChange, error) {
	same, err := isWhatWasRecorded(take, r.takes[rowKey.String()])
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
		if chosen.ChosenOn != reading.EditionFromBookSite {
			if isTheEdition(row, chosen) {
				return editionKept, nil
			}
			fate = apsEditionReplaced
		}
	}
	return fate, w.ChooseEdition(ctx, book.ItemID, reading.BookEdition{
		Title: row.Title, Translators: row.Translators, ISBN: row.ISBN, Format: row.Format, ChosenOn: reading.EditionFromBookSite,
	})
}

func isTheEdition(row ShelvedBook, chosen reading.BookEdition) bool {
	onTheRow, onTheChosen := reading.ISBN13(row.ISBN), reading.ISBN13(chosen.ISBN)
	if onTheRow != "" && onTheChosen != "" {
		return onTheRow == onTheChosen
	}
	return isTheSameText(row.Title, chosen.Title) && canBeOneFormat(row.Format, chosen.Format)
}

func siteRowOf(row ShelvedBook) reading.BookSiteRow {
	return reading.BookSiteRow{Title: row.Title, ISBN: row.ISBN, Format: row.Format, Authors: row.Authors, Translators: row.Translators}
}

func isWhatWasRecorded(claim any, recorded json.RawMessage) (bool, error) {
	encoded, err := json.Marshal(claim)
	return bytes.Equal(encoded, recorded), err
}
