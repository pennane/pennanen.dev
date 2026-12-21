package api

import (
	"cmp"
	"net/http"
	"slices"
	"strings"

	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/verdict"
)

type PublicName struct {
	Title string `json:"title"`
	Slug  string `json:"slug,omitempty"`
}

type WantedBook struct {
	Fields map[string]any `json:"fields"`
	By     []PublicName   `json:"by"`
	Known  *PublicWhole   `json:"known,omitempty"`
}

var readingListFields = []string{kind.FieldTitle, kind.FieldEnglishTitle, kind.FieldOriginalTitle, kind.FieldFirstYear}

func (s *Server) countToRead(r *http.Request, k kind.Kind) (int, error) {
	if k.Wanting != kind.WantedIsAReadingList {
		return 0, nil
	}
	list, err := s.Store.ReadingList(r.Context())
	return len(list), err
}

func (s *Server) publicToRead(w http.ResponseWriter, r *http.Request) {
	k, known := kind.GetListed(r.PathValue("kind"))
	if !known || k.Wanting != kind.WantedIsAReadingList {
		respond(w, 0, nil, store.ErrNotFound)
		return
	}
	list, err := s.Store.ReadingList(r.Context())
	if err != nil {
		respond(w, 0, nil, err)
		return
	}
	books, err := s.wantedBooksOf(r, list)
	respond(w, http.StatusOK, map[string][]WantedBook{"items": books}, err)
}

func (s *Server) wantedBooksOf(r *http.Request, list []store.WantedWork) ([]WantedBook, error) {
	isPublic, err := s.publicRule(r)
	if err != nil {
		return nil, err
	}
	ids := []int64{}
	for _, row := range list {
		ids = append(ids, row.Speaker)
		if row.Shown != 0 {
			ids = append(ids, row.Shown)
		}
	}
	views, err := s.viewsOf(r, ids)
	if err != nil {
		return nil, err
	}
	addresses, err := s.Store.BookAddresses(r.Context(), ids)
	if err != nil {
		return nil, err
	}
	books := make([]WantedBook, 0, len(list))
	rows := slices.Clone(list)
	slices.SortStableFunc(rows, func(a, b store.WantedWork) int {
		return cmp.Or(
			-strings.Compare(a.DecidedAt, b.DecidedAt),
			strings.Compare(strings.ToLower(headingOf(views[a.Speaker])), strings.ToLower(headingOf(views[b.Speaker]))),
		)
	})
	for _, row := range rows {
		speaker := views[row.Speaker]
		by, err := s.publicNamesOfAuthors(r, isPublic, speaker.ID)
		if err != nil {
			return nil, err
		}
		book := WantedBook{Fields: readingListFieldsOf(speaker), By: by}
		if row.Shown != 0 {
			book.Known = &PublicWhole{Kind: kind.Book, Slug: addresses[row.Shown].Slug, Title: verdict.Title(views[row.Shown].Verdicts)}
		}
		books = append(books, book)
	}
	return books, nil
}

func headingOf(v store.ItemView) string {
	return verdict.Title(v.Verdicts)
}

func readingListFieldsOf(v store.ItemView) map[string]any {
	fields := map[string]any{}
	for _, name := range readingListFields {
		if value, present := v.Verdicts.Values[name]; present {
			fields[name] = value
		}
	}
	return fields
}
