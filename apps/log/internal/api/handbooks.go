package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/books"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/finna"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/openlibrary"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/verdict"
)

const (
	refFromFinna       = "finna"
	refFromOpenLibrary = "open-library"
)

func (s *Server) byHand() *books.ByHand {
	return &books.ByHand{Store: s.Store, Sites: BookSites()}
}

type catalogueDown struct {
	name string
	err  error
}

func (c catalogueDown) Error() string { return fmt.Sprintf("%s had no answer: %v", c.name, c.err) }

func respondAboutBooks(w http.ResponseWriter, status int, body any, err error) {
	var down catalogueDown
	if errors.As(err, &down) {
		writeError(w, http.StatusBadGateway, down.Error())
		return
	}
	respond(w, status, body, err)
}

type bookFound struct {
	Ref         string   `json:"ref"`
	Title       string   `json:"title"`
	Authors     []string `json:"authors"`
	Year        string   `json:"year,omitempty"`
	Publisher   string   `json:"publisher,omitempty"`
	Translators []string `json:"translators"`
	ISBN        string   `json:"isbn,omitempty"`
	ItemID      int64    `json:"itemId,omitempty"`
}

type bookSearchView struct {
	Results  []bookFound `json:"results"`
	Problems []string    `json:"problems"`
}

func (s *Server) searchBooks(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	view := bookSearchView{Results: []bookFound{}, Problems: []string{}}
	if query == "" {
		writeJSON(w, http.StatusOK, view)
		return
	}
	known, err := s.byHand().Known(r.Context())
	if err != nil {
		respond(w, 0, nil, err)
		return
	}
	seen := map[string]struct{}{}
	add := func(found bookFound, format reading.Format) {
		if isbn := reading.ISBN13(found.ISBN); isbn != "" {
			if _, twice := seen[isbn]; twice {
				return
			}
			seen[isbn] = struct{}{}
		}
		found.ItemID, _ = books.InTheLog(books.ShelvedBook{Title: found.Title, Authors: found.Authors, ISBN: found.ISBN, Format: format}, known)
		view.Results = append(view.Results, found)
	}
	records, err := s.finnaSearch(r.Context(), query)
	if err != nil {
		view.Problems = append(view.Problems, fmt.Sprintf("Finna had no answer for %s: %v", query, err))
	}
	for _, found := range records {
		edition := found.Edition()
		add(bookFound{
			Ref: refFromFinna + ":" + found.ID, Title: edition.Title, Authors: orEmpty(found.Writers()), Year: edition.Year,
			Publisher: edition.Publisher, Translators: orEmpty(edition.Translators), ISBN: edition.ISBN,
		}, edition.Format)
	}
	editions, err := s.openLibrarySearch(r.Context(), query)
	if err != nil {
		view.Problems = append(view.Problems, fmt.Sprintf("Open Library had no answer for %s: %v", query, err))
	}
	for _, found := range editions {
		add(bookFound{
			Ref: refFromOpenLibrary + ":" + found.Key, Title: found.Title, Authors: orEmpty(found.Authors), Year: found.Year,
			Publisher: found.Publisher, Translators: []string{}, ISBN: found.ISBN,
		}, found.Format)
	}
	writeJSON(w, http.StatusOK, view)
}

var errNotConfigured = errors.New("not configured")

func (s *Server) finnaSearch(ctx context.Context, query string) ([]finna.Record, error) {
	if s.Finna == nil {
		return nil, errNotConfigured
	}
	return s.Finna.Search(ctx, query)
}

func (s *Server) openLibrarySearch(ctx context.Context, query string) ([]openlibrary.Found, error) {
	if s.OpenLibrary == nil {
		return nil, errNotConfigured
	}
	return s.OpenLibrary.Search(ctx, query)
}

type fetched struct {
	edition reading.BookEdition
	writers []string
	record  *finna.Record
}

func (s *Server) fetchRef(ctx context.Context, ref string) (fetched, error) {
	source, id, _ := strings.Cut(ref, ":")
	switch {
	case id == "":
	case source == refFromFinna:
		return s.fetchFromFinna(ctx, ref, id)
	case source == refFromOpenLibrary:
		return s.fetchFromOpenLibrary(ctx, ref, id)
	}
	return fetched{}, fmt.Errorf("%w: %q is not a ref; a ref is finna:<record id> or open-library:<edition key>", store.ErrInvalid, ref)
}

func noLongerThere(ref string) error {
	return fmt.Errorf("%w: %s no longer resolves", store.ErrInvalid, ref)
}

func (s *Server) fetchFromFinna(ctx context.Context, ref, id string) (fetched, error) {
	if s.Finna == nil {
		return fetched{}, catalogueDown{name: "Finna", err: errNotConfigured}
	}
	found, err := s.Finna.Record(ctx, id)
	if errors.Is(err, finna.ErrNoRecord) {
		return fetched{}, noLongerThere(ref)
	}
	if err != nil {
		return fetched{}, catalogueDown{name: "Finna", err: err}
	}
	return fetched{edition: found.Edition(), writers: found.LeadingWriters(), record: &found}, nil
}

func (s *Server) fetchFromOpenLibrary(ctx context.Context, ref, key string) (fetched, error) {
	if s.OpenLibrary == nil {
		return fetched{}, catalogueDown{name: "Open Library", err: errNotConfigured}
	}
	found, err := s.OpenLibrary.Edition(ctx, key)
	if errors.Is(err, openlibrary.ErrNoEdition) {
		return fetched{}, noLongerThere(ref)
	}
	if err != nil {
		return fetched{}, catalogueDown{name: "Open Library", err: err}
	}
	return fetched{edition: found.Edition(), writers: onlyIfAlone(found.Authors)}, nil
}

func onlyIfAlone(authors []string) []string {
	if len(authors) == 1 {
		return authors
	}
	return []string{}
}

type typedEdition struct {
	Title       string         `json:"title"`
	Translators []string       `json:"translators"`
	Publisher   string         `json:"publisher"`
	Year        string         `json:"year"`
	Pages       int            `json:"pages"`
	ISBN        string         `json:"isbn"`
	Format      reading.Format `json:"format"`
	Language    string         `json:"language"`
}

var typedFormats = []reading.Format{reading.FormatPrint, reading.FormatEBook, reading.FormatAudio, reading.FormatTheatre}

func (t typedEdition) edition() (reading.BookEdition, error) {
	edition := reading.BookEdition{
		Title: strings.TrimSpace(t.Title), Translators: t.Translators, Publisher: strings.TrimSpace(t.Publisher), Year: t.Year,
		Pages: t.Pages, ISBN: t.ISBN, Format: t.Format, Language: t.Language, ChosenOn: reading.EditionTyped,
	}
	book, _ := kind.Get(kind.Book)
	switch {
	case edition.Title == "":
		return edition, fmt.Errorf("%w: a typed book needs a title", store.ErrInvalid)
	case edition.ISBN != "" && reading.ISBN13(edition.ISBN) == "":
		return edition, fmt.Errorf("%w: %s is not an ISBN", store.ErrInvalid, edition.ISBN)
	case edition.Pages < 0:
		return edition, fmt.Errorf("%w: pages cannot be fewer than none", store.ErrInvalid)
	case edition.Year != "" && book.ValidateOverride("published", edition.Year) != nil:
		return edition, fmt.Errorf("%w: %q is not a year", store.ErrInvalid, edition.Year)
	case edition.Format == reading.FormatUnknown:
		edition.Format = reading.FormatPrint
	case !slices.Contains(typedFormats, edition.Format):
		return edition, fmt.Errorf("%w: format is print, e-book, audio or theatre", store.ErrInvalid)
	}
	return edition, nil
}

type typedBook struct {
	typedEdition
	Author string   `json:"author"`
	With   []string `json:"with"`
}

type bookToAdd struct {
	Ref        string     `json:"ref"`
	Author     string     `json:"author"`
	Typed      *typedBook `json:"typed"`
	SameWorkAs int64      `json:"sameWorkAs"`
}

func (s *Server) handBookOf(ctx context.Context, body bookToAdd) (books.HandBook, error) {
	book := books.HandBook{SameWorkAs: body.SameWorkAs}
	switch {
	case body.Ref != "" && body.Typed == nil:
		found, err := s.fetchRef(ctx, body.Ref)
		if err != nil {
			return book, err
		}
		book.Edition, book.Record = found.edition, found.record
		if len(found.writers) > 0 {
			book.Main, book.With = found.writers[0], found.writers[1:]
		}
		if body.Author != "" {
			book.Main, book.With = body.Author, nil
		}
		return book, nil
	case body.Typed != nil && body.Ref == "" && body.Author == "":
		edition, err := body.Typed.edition()
		book.Edition, book.Main, book.With = edition, body.Typed.Author, body.Typed.With
		return book, err
	}
	return book, fmt.Errorf("%w: add a book from a ref or typed, not both", store.ErrInvalid)
}

func (s *Server) addBook(w http.ResponseWriter, r *http.Request) {
	var body bookToAdd
	if !readJSON(w, r, &body) {
		return
	}
	book, err := s.handBookOf(r.Context(), body)
	if err != nil {
		respondAboutBooks(w, 0, nil, err)
		return
	}
	release := s.Store.HoldBooks()
	defer release()
	itemID, arrival, err := s.byHand().Add(r.Context(), book)
	if err != nil {
		respond(w, 0, nil, err)
		return
	}
	status := http.StatusOK
	if arrival == books.ArrivedAsNew {
		status = http.StatusCreated
		defer s.startIfConfigured(r.Context(), books.FactsSyncName)
		if !s.authorsFollow(w, r, "the book is added", []string{}) {
			return
		}
	}
	view, err := s.Store.GetItem(r.Context(), itemID)
	respond(w, status, view, err)
}

func (s *Server) authorsFollow(w http.ResponseWriter, r *http.Request, saved string, problems []string) bool {
	if err := s.Store.Propose(context.WithoutCancel(r.Context()), books.AuthorProposer.Source); err != nil {
		slog.Error(saved+", but the author rule did not run", "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"error":    saved + ", but the authors' statuses are not up to date yet; they catch up the next time the rules run",
			"problems": problems,
		})
		return false
	}
	return true
}

type versionStanding string

const (
	mainVersion  versionStanding = "main"
	otherVersion versionStanding = "other"
)

type versionView struct {
	BookID   int64           `json:"bookId"`
	Title    string          `json:"title"`
	Format   string          `json:"format,omitempty"`
	Language string          `json:"language,omitempty"`
	Version  versionStanding `json:"version"`
}

type contentView struct {
	WorkID int64  `json:"workId"`
	Title  string `json:"title"`
	BookID int64  `json:"bookId,omitempty"`
}

type bookNamed struct {
	BookID int64  `json:"bookId"`
	Title  string `json:"title"`
}

type editionPageView struct {
	Standing  store.BookEditionStanding `json:"standing"`
	Edition   reading.BookEdition       `json:"edition"`
	Suggested *reading.BookEdition      `json:"suggested,omitempty"`
	WorkID    int64                     `json:"workId"`
	Versions  []versionView             `json:"versions"`
	Contents  []contentView             `json:"contents"`
	ReadIn    *bookNamed                `json:"readIn"`
	AlsoIn    []bookNamed               `json:"alsoIn"`
}

func (s *Server) editionPage(ctx context.Context, bookID int64) (editionPageView, error) {
	shown, err := s.byHand().Edition(ctx, bookID)
	if err != nil {
		return editionPageView{}, err
	}
	around, err := s.Store.SurroundingsOf(ctx, bookID)
	if err != nil {
		return editionPageView{}, err
	}
	page := editionPageView{
		Standing: shown.Standing, Edition: shown.Edition, Suggested: shown.Suggested, WorkID: around.WorkID,
		Versions: []versionView{}, Contents: []contentView{}, AlsoIn: []bookNamed{},
	}
	for i, versionID := range around.Versions {
		version, err := s.Store.GetItem(ctx, versionID)
		if err != nil {
			return page, err
		}
		standing := otherVersion
		if i == 0 {
			standing = mainVersion
		}
		page.Versions = append(page.Versions, versionView{
			BookID: versionID, Title: verdict.Title(version.Verdicts), Format: textOf(version.Verdicts, "format"),
			Language: textOf(version.Verdicts, "language"), Version: standing,
		})
	}
	for _, workID := range around.Contents {
		content, err := s.contentOf(ctx, workID)
		if err != nil {
			return page, err
		}
		page.Contents = append(page.Contents, content)
	}
	if around.ReadIn != 0 {
		collection, err := s.bookNamed(ctx, around.ReadIn)
		if err != nil {
			return page, err
		}
		page.ReadIn = &collection
	}
	for _, collectionID := range around.AlsoIn {
		collection, err := s.bookNamed(ctx, collectionID)
		if err != nil {
			return page, err
		}
		page.AlsoIn = append(page.AlsoIn, collection)
	}
	return page, nil
}

func textOf(shown verdict.Verdicts, field string) string {
	value, _ := shown.Values[field].(string)
	return value
}

func (s *Server) bookNamed(ctx context.Context, bookID int64) (bookNamed, error) {
	book, err := s.Store.GetItem(ctx, bookID)
	return bookNamed{BookID: bookID, Title: verdict.Title(book.Verdicts)}, err
}

func (s *Server) contentOf(ctx context.Context, workID int64) (contentView, error) {
	versions, err := s.Store.VersionsOf(ctx, workID)
	if err != nil {
		return contentView{}, err
	}
	if len(versions) > 0 {
		main, err := s.bookNamed(ctx, versions[0])
		return contentView{WorkID: workID, Title: main.Title, BookID: main.BookID}, err
	}
	work, err := s.Store.GetItem(ctx, workID)
	return contentView{WorkID: workID, Title: verdict.Title(work.Verdicts)}, err
}

func (s *Server) bookEdition(w http.ResponseWriter, r *http.Request) {
	if bookID, ok := pathID(w, r); ok {
		page, err := s.editionPage(r.Context(), bookID)
		respond(w, http.StatusOK, page, err)
	}
}

func (s *Server) answerWithEditionPage(w http.ResponseWriter, r *http.Request, bookID int64) {
	page, err := s.editionPage(r.Context(), bookID)
	respond(w, http.StatusOK, page, err)
}

type editionConfirmation string

const confirmTheSuggestion editionConfirmation = "suggested"

type editionChoice struct {
	Confirm editionConfirmation `json:"confirm"`
	Ref     string              `json:"ref"`
	Typed   *typedEdition       `json:"typed"`
}

func (s *Server) chooseBookEdition(w http.ResponseWriter, r *http.Request) {
	bookID, ok := pathID(w, r)
	var choice editionChoice
	if !ok || !readJSON(w, r, &choice) {
		return
	}
	if _, err := s.byHand().Edition(r.Context(), bookID); err != nil {
		respond(w, 0, nil, err)
		return
	}
	var err error
	switch {
	case choice.Confirm == confirmTheSuggestion && choice.Ref == "" && choice.Typed == nil:
		release := s.Store.HoldBooks()
		defer release()
		err = s.byHand().Confirm(r.Context(), bookID)
	case choice.Confirm == "" && choice.Ref != "" && choice.Typed == nil:
		err = s.chooseFetchedEdition(r.Context(), bookID, choice.Ref)
	case choice.Confirm == "" && choice.Ref == "" && choice.Typed != nil:
		err = s.chooseTypedEdition(r.Context(), bookID, *choice.Typed)
	default:
		err = fmt.Errorf("%w: choose an edition with confirm, a ref or typed, one of them", store.ErrInvalid)
	}
	if err != nil {
		respondAboutBooks(w, 0, nil, err)
		return
	}
	s.startIfConfigured(r.Context(), books.FactsSyncName)
	s.answerWithEditionPage(w, r, bookID)
}

func (s *Server) chooseFetchedEdition(ctx context.Context, bookID int64, ref string) error {
	found, err := s.fetchRef(ctx, ref)
	if err != nil {
		return err
	}
	release := s.Store.HoldBooks()
	defer release()
	return s.byHand().ChooseEdition(ctx, bookID, found.edition, found.record)
}

func (s *Server) chooseTypedEdition(ctx context.Context, bookID int64, typed typedEdition) error {
	edition, err := typed.edition()
	if err != nil {
		return err
	}
	release := s.Store.HoldBooks()
	defer release()
	return s.byHand().ChooseEdition(ctx, bookID, edition, nil)
}

type workDecision string

const (
	decideSameWork workDecision = "same-work-as"
	decideSeparate workDecision = "separate"
)

type workAnswer struct {
	Decision workDecision `json:"decision"`
	BookID   *int64       `json:"bookId"`
}

func (s *Server) decideBookWork(w http.ResponseWriter, r *http.Request) {
	bookID, ok := pathID(w, r)
	var answer workAnswer
	if !ok || !readJSON(w, r, &answer) {
		return
	}
	release := s.Store.HoldBooks()
	defer release()
	problems := []string{}
	var err error
	switch {
	case answer.Decision == decideSameWork && answer.BookID != nil:
		problems, err = s.byHand().JoinTheWorkOf(r.Context(), bookID, *answer.BookID)
	case answer.Decision == decideSeparate && answer.BookID == nil:
		err = s.byHand().Separate(r.Context(), bookID)
	default:
		err = fmt.Errorf("%w: decision is %s with a bookId, or %s alone", store.ErrInvalid, decideSameWork, decideSeparate)
	}
	if err != nil {
		respond(w, 0, nil, err)
		return
	}
	defer s.startIfConfigured(r.Context(), books.FactsSyncName)
	if s.authorsFollow(w, r, "the work is saved", problems) {
		writeJSON(w, http.StatusOK, answerView{Problems: problems})
	}
}

func (s *Server) makeMainVersion(w http.ResponseWriter, r *http.Request) {
	bookID, ok := pathID(w, r)
	if !ok {
		return
	}
	release := s.Store.HoldBooks()
	defer release()
	if err := s.Store.SetMainVersion(r.Context(), bookID); err != nil {
		respond(w, 0, nil, err)
		return
	}
	s.answerWithEditionPage(w, r, bookID)
}

type contentBody struct {
	BookID int64  `json:"bookId"`
	Title  string `json:"title"`
}

func (s *Server) setBookContents(w http.ResponseWriter, r *http.Request) {
	bookID, ok := pathID(w, r)
	var body []contentBody
	if !ok || !readJSON(w, r, &body) {
		return
	}
	contents := make([]books.Content, len(body))
	for i, content := range body {
		contents[i] = books.Content{BookID: content.BookID, Title: content.Title}
	}
	release := s.Store.HoldBooks()
	defer release()
	if err := s.byHand().SetContents(r.Context(), bookID, contents); err != nil {
		respond(w, 0, nil, err)
		return
	}
	s.answerWithEditionPage(w, r, bookID)
}

type readInBody struct {
	BookID int64 `json:"bookId"`
}

func (s *Server) setReadIn(w http.ResponseWriter, r *http.Request) {
	bookID, ok := pathID(w, r)
	var body readInBody
	if !ok || !readJSON(w, r, &body) {
		return
	}
	if body.BookID == 0 {
		respond(w, 0, nil, fmt.Errorf("%w: name the collection with bookId", store.ErrInvalid))
		return
	}
	s.readIn(w, r, bookID, body.BookID)
}

func (s *Server) clearReadIn(w http.ResponseWriter, r *http.Request) {
	if bookID, ok := pathID(w, r); ok {
		s.readIn(w, r, bookID, 0)
	}
}

func (s *Server) readIn(w http.ResponseWriter, r *http.Request, bookID, collectionID int64) {
	release := s.Store.HoldBooks()
	defer release()
	if err := s.byHand().ReadIn(r.Context(), bookID, collectionID); err != nil {
		respond(w, 0, nil, err)
		return
	}
	s.answerWithEditionPage(w, r, bookID)
}
