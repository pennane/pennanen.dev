package reading

import (
	"encoding/json"
	"errors"
	"html"
	"regexp"
	"slices"
	"strings"
)

type Format string

const (
	FormatUnknown Format = ""
	FormatPrint   Format = "print"
	FormatEBook   Format = "e-book"
	FormatAudio   Format = "audio"
	FormatTheatre Format = "theatre"
)

type EditionOrigin string

const (
	EditionFromFinna       EditionOrigin = "finna"
	EditionFromOpenLibrary EditionOrigin = "open-library"
	EditionFromBookSite    EditionOrigin = "book-site"
	EditionTyped           EditionOrigin = "typed"
	EditionConfirmed       EditionOrigin = "confirmed"
)

type BookEdition struct {
	Title       string        `json:"title"`
	Translators []string      `json:"translators,omitempty"`
	Publisher   string        `json:"publisher,omitempty"`
	Year        string        `json:"year,omitempty"`
	Pages       int           `json:"pages,omitempty"`
	ISBN        string        `json:"isbn,omitempty"`
	Format      Format        `json:"format,omitempty"`
	Language    string        `json:"language,omitempty"`
	ChosenOn    EditionOrigin `json:"chosenOn"`
}

func readBookEdition(raw json.RawMessage) (map[string]any, error) {
	var edition BookEdition
	if err := json.Unmarshal(raw, &edition); err != nil {
		return nil, err
	}
	values := map[string]any{
		"title":       edition.Title,
		"translators": edition.Translators,
		"publisher":   edition.Publisher,
		"published":   edition.Year,
		"isbn":        edition.ISBN,
		"format":      string(edition.Format),
		"language":    edition.Language,
		"chosen_on":   string(edition.ChosenOn),
	}
	if edition.Pages > 0 {
		values["pages"] = int64(edition.Pages)
	}
	return withoutEmpty(values), nil
}

type BookVersion struct {
	Work     string   `json:"work"`
	Contains []string `json:"contains,omitempty"`
	ReadIn   string   `json:"readIn,omitempty"`
}

func readBookVersion(raw json.RawMessage) (map[string]any, error) {
	var version BookVersion
	if err := json.Unmarshal(raw, &version); err != nil {
		return nil, err
	}
	return withoutEmpty(map[string]any{"work": version.Work, "contains": version.Contains, "read_in": version.ReadIn}), nil
}

type MainChosenBy string

const (
	MainByFirstRating MainChosenBy = "first-rating"
	MainByAP          MainChosenBy = "ap"
)

type MainVersion struct {
	Book     string       `json:"book"`
	ChosenBy MainChosenBy `json:"chosenBy"`
}

func readMainVersion(raw json.RawMessage) (map[string]any, error) {
	var main MainVersion
	if err := json.Unmarshal(raw, &main); err != nil {
		return nil, err
	}
	return withoutEmpty(map[string]any{"book": main.Book, "chosen_by": string(main.ChosenBy)}), nil
}

type SettledBy string

const (
	SettledByImport    SettledBy = "import"
	SettledByCatalogue SettledBy = "catalogue"
	SettledByAP        SettledBy = "ap"
)

type BookCredits struct {
	Main      string    `json:"main"`
	With      []string  `json:"with,omitempty"`
	SettledBy SettledBy `json:"settledBy"`
}

var errCreditsWithoutAMainAuthor = errors.New("book credits name no main author")

func readBookCredits(raw json.RawMessage) (map[string]any, error) {
	var credits BookCredits
	if err := json.Unmarshal(raw, &credits); err != nil {
		return nil, err
	}
	if credits.Main == "" {
		return nil, errCreditsWithoutAMainAuthor
	}
	return withoutEmpty(map[string]any{
		"authors":    slices.Concat([]string{credits.Main}, credits.With),
		"main":       credits.Main,
		"with":       credits.With,
		"settled_by": string(credits.SettledBy),
	}), nil
}

type BookSiteRow struct {
	Title       string   `json:"title"`
	ISBN        string   `json:"isbn,omitempty"`
	Format      Format   `json:"format,omitempty"`
	Authors     []string `json:"authors,omitempty"`
	Translators []string `json:"translators,omitempty"`
}

func readBookSiteRow(raw json.RawMessage) (map[string]any, error) {
	var row BookSiteRow
	if err := json.Unmarshal(raw, &row); err != nil {
		return nil, err
	}
	return withoutEmpty(map[string]any{
		"title":       row.Title,
		"isbn":        row.ISBN,
		"format":      string(row.Format),
		"authors":     row.Authors,
		"translators": row.Translators,
	}), nil
}

type Shelf string

const (
	ShelfNone    Shelf = "none"
	ShelfWant    Shelf = "want"
	ShelfReading Shelf = "reading"
	ShelfRead    Shelf = "read"
	ShelfDropped Shelf = "dropped"
)

type BookSiteTake struct {
	Shelf      Shelf    `json:"shelf"`
	ShelfSince string   `json:"shelfSince,omitempty"`
	Rating     *float64 `json:"rating,omitempty"`
	Review     string   `json:"review,omitempty"`
	LastRead   string   `json:"lastRead,omitempty"`
	DateAdded  string   `json:"dateAdded,omitempty"`
}

func readBookSiteTake(raw json.RawMessage) (map[string]any, error) {
	var take BookSiteTake
	if err := json.Unmarshal(raw, &take); err != nil {
		return nil, err
	}
	values := map[string]any{
		"shelf":       string(take.Shelf),
		"shelf_since": take.ShelfSince,
		"review":      plainText(take.Review),
		"last_read":   take.LastRead,
		"date_added":  take.DateAdded,
	}
	if take.Rating != nil {
		values["rating"] = *take.Rating
	}
	return withoutEmpty(values), nil
}

type BookWork struct {
	Title string `json:"title"`
}

func readBookWork(raw json.RawMessage) (map[string]any, error) {
	var work BookWork
	if err := json.Unmarshal(raw, &work); err != nil {
		return nil, err
	}
	return withoutEmpty(map[string]any{"title": work.Title}), nil
}

type WikidataWork struct {
	EnglishTitle  string `json:"englishTitle,omitempty"`
	OriginalTitle string `json:"originalTitle,omitempty"`
	FirstYear     string `json:"firstYear,omitempty"`
}

func readWikidataWork(raw json.RawMessage) (map[string]any, error) {
	var work WikidataWork
	if err := json.Unmarshal(raw, &work); err != nil {
		return nil, err
	}
	return withoutEmpty(map[string]any{
		"english_title":   work.EnglishTitle,
		"original_title":  work.OriginalTitle,
		"first_published": work.FirstYear,
	}), nil
}

type OpenLibraryWork struct {
	FirstYear string `json:"firstYear"`
}

func readOpenLibraryWork(raw json.RawMessage) (map[string]any, error) {
	var work OpenLibraryWork
	if err := json.Unmarshal(raw, &work); err != nil {
		return nil, err
	}
	return withoutEmpty(map[string]any{"first_published": work.FirstYear}), nil
}

type FinnaTitle struct {
	OriginalTitle string `json:"originalTitle"`
}

func readFinnaTitle(raw json.RawMessage) (map[string]any, error) {
	var title FinnaTitle
	if err := json.Unmarshal(raw, &title); err != nil {
		return nil, err
	}
	return withoutEmpty(map[string]any{"original_title": title.OriginalTitle}), nil
}

type finnaRecord struct {
	ID    string   `json:"id"`
	Title string   `json:"title"`
	ISBNs []string `json:"isbns"`
}

func readFinnaRecord(raw json.RawMessage) (map[string]any, error) {
	var found finnaRecord
	if err := json.Unmarshal(raw, &found); err != nil {
		return nil, err
	}
	return withoutEmpty(map[string]any{"record_id": found.ID, "title": found.Title, "isbns": found.ISBNs}), nil
}

type AuthorName struct {
	Name string `json:"name"`
}

func readAuthorName(raw json.RawMessage) (map[string]any, error) {
	var author AuthorName
	if err := json.Unmarshal(raw, &author); err != nil {
		return nil, err
	}
	return withoutEmpty(map[string]any{"title": author.Name}), nil
}

type WikidataAuthor struct {
	Name    string `json:"name"`
	Born    string `json:"born,omitempty"`
	Died    string `json:"died,omitempty"`
	Country string `json:"country,omitempty"`
}

func readWikidataAuthor(raw json.RawMessage) (map[string]any, error) {
	var author WikidataAuthor
	if err := json.Unmarshal(raw, &author); err != nil {
		return nil, err
	}
	return withoutEmpty(map[string]any{
		"title":   author.Name,
		"born":    author.Born,
		"died":    author.Died,
		"country": author.Country,
	}), nil
}

var (
	lineBreakTags = regexp.MustCompile(`(?i)<br\s*/?>|</(?:p|div|li|h[1-6])>`)
	markupTags    = regexp.MustCompile(`</?[a-zA-Z][^>]*>`)
	blankLineRuns = regexp.MustCompile(`\n{3,}`)
)

func plainText(review string) string {
	withBreaks := lineBreakTags.ReplaceAllString(review, "\n")
	unmarked := html.UnescapeString(markupTags.ReplaceAllString(withBreaks, ""))
	return strings.TrimSpace(blankLineRuns.ReplaceAllString(unmarked, "\n\n"))
}
