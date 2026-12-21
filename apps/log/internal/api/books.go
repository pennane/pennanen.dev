package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"

	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/books"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/storygraph"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/syncs"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
)

const (
	BookImportSyncName = "book-import"
	maxBookImportBytes = 8 << 20
)

type bookSite struct {
	site books.Site
	read func(file []byte) ([]books.ShelvedBook, error)
}

var bookSites = map[string]bookSite{
	"storygraph": {site: storygraph.Site, read: storygraph.ParseExport},
}

func bookSiteOfRows(rowSource string) (bookSite, bool) {
	for _, known := range bookSites {
		if known.site.Row == rowSource {
			return known, true
		}
	}
	return bookSite{}, false
}

func (s *Server) importBooks(w http.ResponseWriter, r *http.Request) {
	site, known := bookSites[r.PathValue("site")]
	if !known {
		writeError(w, http.StatusNotFound, r.PathValue("site")+" is not a book site")
		return
	}
	file, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBookImportBytes))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "the file is larger than 8 MB")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	rows, err := site.read(file)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.booksBeingWritten.Lock()
	defer s.booksBeingWritten.Unlock()
	importer := &books.Importer{Store: s.Store}
	run, err := syncs.New(r.Context(), BookImportSyncName, books.AuthorProposer.Source, func(ctx context.Context, p *syncs.Progress) error {
		return importer.Import(ctx, p, site.site, rows)
	}, s.Store, nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, run.Run(context.WithoutCancel(r.Context())))
}

type bookSaid struct {
	Title   string         `json:"title"`
	ISBN    string         `json:"isbn,omitempty"`
	Format  reading.Format `json:"format,omitempty"`
	Authors []string       `json:"authors"`
}

type heldCandidateView struct {
	ItemID int64     `json:"itemId"`
	Title  string    `json:"title"`
	Row    *bookSaid `json:"row,omitempty"`
	Shown  bookSaid  `json:"shown"`
}

type heldRowView struct {
	ID         int64               `json:"id"`
	Reason     store.HeldReason    `json:"reason"`
	Title      string              `json:"title"`
	Authors    []string            `json:"authors"`
	ISBN       string              `json:"isbn,omitempty"`
	Format     reading.Format      `json:"format,omitempty"`
	Shelf      reading.Shelf       `json:"shelf"`
	Candidates []heldCandidateView `json:"candidates"`
}

func (s *Server) heldBooks(w http.ResponseWriter, r *http.Request) {
	held, err := s.Store.HeldRows(r.Context())
	if err != nil {
		respond(w, 0, nil, err)
		return
	}
	knownBySite := map[string][]store.KnownBook{}
	views := []heldRowView{}
	for _, row := range held {
		if _, loaded := knownBySite[row.RowSource]; !loaded {
			if knownBySite[row.RowSource], err = s.Store.KnownBooks(r.Context(), row.RowSource); err != nil {
				respond(w, 0, nil, err)
				return
			}
		}
		view, err := heldRowViewOf(row, knownBySite[row.RowSource])
		if err != nil {
			respond(w, 0, nil, err)
			return
		}
		views = append(views, view)
	}
	writeJSON(w, http.StatusOK, views)
}

func heldRowViewOf(held store.HeldRow, known []store.KnownBook) (heldRowView, error) {
	var row books.ShelvedBook
	if err := json.Unmarshal(held.Row, &row); err != nil {
		return heldRowView{}, fmt.Errorf("held row %d: %w", held.ID, err)
	}
	view := heldRowView{
		ID: held.ID, Reason: held.Reason, Title: row.Title, Authors: orEmpty(row.Authors),
		ISBN: row.ISBN, Format: row.Format, Shelf: row.Shelf, Candidates: []heldCandidateView{},
	}
	for _, itemID := range held.Candidates {
		at := slices.IndexFunc(known, func(book store.KnownBook) bool { return book.ItemID == itemID })
		if at >= 0 {
			view.Candidates = append(view.Candidates, candidateViewOf(known[at]))
		}
	}
	return view, nil
}

func candidateViewOf(book store.KnownBook) heldCandidateView {
	view := heldCandidateView{
		ItemID: book.ItemID,
		Title:  book.Title,
		Shown:  bookSaid{Title: book.Title, ISBN: book.ISBN, Format: book.Format, Authors: orEmpty(book.Authors)},
	}
	if len(book.Rows) > 0 {
		view.Row = &bookSaid{Title: book.RowTitle, ISBN: book.RowISBN, Format: book.RowFormat, Authors: orEmpty(book.RowAuthors)}
	}
	return view
}

type heldDecision string

const (
	decideSameEntry      heldDecision = "same-entry"
	decideAnotherVersion heldDecision = "another-version"
)

type heldAnswer struct {
	Decision heldDecision `json:"decision"`
	ItemID   *int64       `json:"itemId"`
}

func (a heldAnswer) check(candidates []int64) error {
	switch a.Decision {
	case decideSameEntry:
		if a.ItemID == nil {
			return fmt.Errorf("%w: same-entry names the book with itemId", store.ErrInvalid)
		}
		if !slices.Contains(candidates, *a.ItemID) {
			return fmt.Errorf("%w: book %d is not one of the candidates", store.ErrInvalid, *a.ItemID)
		}
	case decideAnotherVersion:
		if a.ItemID != nil {
			return fmt.Errorf("%w: another-version takes no itemId", store.ErrInvalid)
		}
	default:
		return fmt.Errorf("%w: decision is %s or %s", store.ErrInvalid, decideSameEntry, decideAnotherVersion)
	}
	return nil
}

func (s *Server) answerHeldBook(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var answer heldAnswer
	if !ok || !readJSON(w, r, &answer) {
		return
	}
	s.booksBeingWritten.Lock()
	defer s.booksBeingWritten.Unlock()
	held, err := s.Store.HeldRow(r.Context(), id)
	if err == nil {
		err = answer.check(held.Candidates)
	}
	if err != nil {
		respond(w, 0, nil, err)
		return
	}
	if err := s.settleHeldBook(r.Context(), held, answer); err != nil {
		respond(w, 0, nil, err)
		return
	}
	s.mutated(w, nil)
}

func (s *Server) settleHeldBook(ctx context.Context, held store.HeldRow, answer heldAnswer) error {
	site, known := bookSiteOfRows(held.RowSource)
	if !known {
		return fmt.Errorf("held row %d is from %s, which has no reader", held.ID, held.RowSource)
	}
	var row books.ShelvedBook
	if err := json.Unmarshal(held.Row, &row); err != nil {
		return fmt.Errorf("held row %d: %w", held.ID, err)
	}
	importer := &books.Importer{Store: s.Store}
	recorded, err := importer.Recorded(ctx, site.site)
	if err != nil {
		return err
	}
	err = s.Store.WriteBooks(ctx, func(w *store.BookWriter) error {
		var err error
		switch answer.Decision {
		case decideSameEntry:
			_, err = recorded.MoveOnto(ctx, w, row, *answer.ItemID)
		case decideAnotherVersion:
			_, err = recorded.LogAsNew(ctx, w, row)
		}
		if err != nil {
			return err
		}
		return w.RemoveHeldRow(ctx, held.ID)
	})
	if err != nil {
		return err
	}
	return importer.Propose(context.WithoutCancel(ctx))
}

func (s *Server) unclearAuthors(w http.ResponseWriter, r *http.Request) {
	unclear := []books.UnclearBook{}
	importer := &books.Importer{Store: s.Store}
	for _, site := range bookSites {
		found, err := importer.UnclearAuthors(r.Context(), site.site)
		if err != nil {
			respond(w, 0, nil, err)
			return
		}
		unclear = append(unclear, found...)
	}
	writeJSON(w, http.StatusOK, unclear)
}

type creditsBody struct {
	Main string   `json:"main"`
	With []string `json:"with"`
}

type creditsView struct {
	Main      string            `json:"main"`
	With      []string          `json:"with"`
	SettledBy reading.SettledBy `json:"settledBy"`
}

func (s *Server) putBookCredits(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var body creditsBody
	if !ok || !readJSON(w, r, &body) {
		return
	}
	credits := reading.BookCredits{Main: body.Main, With: body.With, SettledBy: reading.SettledByAP}
	if err := s.Store.SetCredits(r.Context(), id, credits); err != nil {
		respond(w, 0, nil, err)
		return
	}
	if err := s.Store.Propose(context.WithoutCancel(r.Context()), books.AuthorProposer.Source); err != nil {
		slog.Error("the credits are saved, but the authors' statuses are not", "err", err)
		writeError(w, http.StatusInternalServerError, "the credits are saved, but the authors' statuses are not")
		return
	}
	writeJSON(w, http.StatusOK, creditsView{Main: credits.Main, With: orEmpty(credits.With), SettledBy: credits.SettledBy})
}
