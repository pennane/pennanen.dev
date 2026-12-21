package storygraph

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/books"
)

var Site = books.Site{Row: record.SourceStoryGraph, Take: record.SourceStoryGraphTake}

var (
	ErrNotAnExport = errors.New("this file has no Title, Authors and Read Status columns; is it a StoryGraph export?")
	ErrEmptyExport = errors.New("this StoryGraph export has no books")
)

const (
	columnTitle        = "Title"
	columnAuthors      = "Authors"
	columnContributors = "Contributors"
	columnISBN         = "ISBN/UID"
	columnFormat       = "Format"
	columnStatus       = "Read Status"
	columnDateAdded    = "Date Added"
	columnLastRead     = "Last Date Read"
	columnRating       = "Star Rating"
	columnReview       = "Review"

	byteOrderMark = "\xef\xbb\xbf"

	anyNumberOfFields = -1
	dateLayout        = "2006/01/02"
	translatorTag     = "translator"
	maxStars          = 5
)

var requiredColumns = []string{columnTitle, columnAuthors, columnStatus}

var shelves = map[string]reading.Shelf{
	"":                  reading.ShelfNone,
	"to-read":           reading.ShelfWant,
	"currently-reading": reading.ShelfReading,
	"read":              reading.ShelfRead,
	"did-not-finish":    reading.ShelfDropped,
}

var formats = map[string]reading.Format{
	"hardcover": reading.FormatPrint,
	"paperback": reading.FormatPrint,
	"digital":   reading.FormatEBook,
	"audio":     reading.FormatAudio,
}

type row map[string]string

func ParseExport(export []byte) ([]books.ShelvedBook, error) {
	reader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(export, []byte(byteOrderMark))))
	reader.FieldsPerRecord = anyNumberOfFields
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("reading the csv: %w", err)
	}
	if len(records) == 0 {
		return nil, ErrNotAnExport
	}
	header := records[0]
	for _, column := range requiredColumns {
		if !contains(header, column) {
			return nil, ErrNotAnExport
		}
	}
	if len(records) == 1 {
		return nil, ErrEmptyExport
	}
	shelved := make([]books.ShelvedBook, 0, len(records)-1)
	for i, cells := range records[1:] {
		rowNumber := i + 2
		book, err := shelvedBook(header, cells)
		if err != nil {
			return nil, fmt.Errorf("row %d (%s): %w", rowNumber, titleOf(header, cells), err)
		}
		shelved = append(shelved, book)
	}
	return shelved, nil
}

func contains(header []string, column string) bool {
	for _, name := range header {
		if strings.TrimSpace(name) == column {
			return true
		}
	}
	return false
}

func titleOf(header, cells []string) string {
	for i, name := range header {
		if strings.TrimSpace(name) == columnTitle && i < len(cells) {
			return cells[i]
		}
	}
	return ""
}

func shelvedBook(header, cells []string) (books.ShelvedBook, error) {
	if len(cells) != len(header) {
		return books.ShelvedBook{}, fmt.Errorf("has %d columns, the header has %d", len(cells), len(header))
	}
	r := row{}
	for i, name := range header {
		r[strings.TrimSpace(name)] = cells[i]
	}
	title := strings.TrimSpace(r[columnTitle])
	if title == "" {
		return books.ShelvedBook{}, errors.New("has no title")
	}
	shelf, known := shelves[strings.ToLower(strings.TrimSpace(r[columnStatus]))]
	if !known {
		return books.ShelvedBook{}, fmt.Errorf("unknown read status %q", r[columnStatus])
	}
	rating, err := ratingOf(r[columnRating])
	if err != nil {
		return books.ShelvedBook{}, err
	}
	dateAdded, err := dateOf(r[columnDateAdded])
	if err != nil {
		return books.ShelvedBook{}, err
	}
	lastRead, err := dateOf(r[columnLastRead])
	if err != nil {
		return books.ShelvedBook{}, err
	}
	authors := names(r[columnAuthors])
	return books.ShelvedBook{
		Title:       title,
		Authors:     authors,
		Translators: translatorsOf(r[columnContributors], authors),
		ISBN:        reading.ISBN13(r[columnISBN]),
		Format:      formats[strings.ToLower(strings.TrimSpace(r[columnFormat]))],
		Shelf:       shelf,
		Rating:      rating,
		Review:      strings.TrimSpace(r[columnReview]),
		LastRead:    lastRead,
		DateAdded:   dateAdded,
	}, nil
}

func ratingOf(text string) (*float64, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, nil
	}
	rating, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return nil, fmt.Errorf("star rating %q is not a number", text)
	}
	if !isQuarterStars(rating) {
		return nil, fmt.Errorf("star rating %q is not between 0 and 5 in quarter steps", text)
	}
	return &rating, nil
}

func isQuarterStars(rating float64) bool {
	return rating >= 0 && rating <= maxStars && rating*4 == math.Trunc(rating*4)
}

func dateOf(text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", nil
	}
	parsed, err := time.Parse(dateLayout, text)
	if err != nil {
		return "", fmt.Errorf("date %q is not YYYY/MM/DD", text)
	}
	return parsed.Format(time.DateOnly), nil
}

func names(list string) []string {
	var found []string
	for _, name := range strings.Split(list, ",") {
		if name = strings.TrimSpace(name); name != "" {
			found = append(found, name)
		}
	}
	return found
}

func translatorsOf(contributors string, authors []string) []string {
	var translators []string
	for _, listed := range names(contributors) {
		name, role, tagged := strings.Cut(listed, "(")
		if !tagged || strings.ToLower(strings.TrimSpace(strings.TrimSuffix(role, ")"))) != translatorTag {
			continue
		}
		if name = strings.TrimSpace(name); !isAmong(authors, name) {
			translators = append(translators, name)
		}
	}
	return translators
}

func isAmong(people []string, name string) bool {
	for _, person := range people {
		if reading.Normalized(person) == reading.Normalized(name) {
			return true
		}
	}
	return false
}
