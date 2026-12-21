package storygraph

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/books"
)

const header = "Title,Authors,Contributors,ISBN/UID,Format,Read Status,Date Added,Last Date Read,Dates Read,Read Count,Moods,Pace,Character- or Plot-Driven?,Strong Character Development?,Loveable Characters?,Diverse Characters?,Flawed Characters?,Star Rating,Review,Content Warnings,Content Warning Description,Tags,Owned?\n"

type fields struct {
	title, authors, contributors, isbn, format, status, added, lastRead, rating, review string
}

func (f fields) line() string {
	cells := []string{f.title, f.authors, f.contributors, f.isbn, f.format, f.status, f.added, f.lastRead, "", "", "", "", "", "", "", "", "", f.rating, f.review, "", "", "", ""}
	for i, cell := range cells {
		cells[i] = `"` + strings.ReplaceAll(cell, `"`, `""`) + `"`
	}
	return strings.Join(cells, ",") + "\n"
}

func parseOne(t *testing.T, f fields) books.ShelvedBook {
	t.Helper()
	got, err := ParseExport([]byte(header + f.line()))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d books", len(got))
	}
	return got[0]
}

func TestStoryGraphIsNamedByItsRecordSources(t *testing.T) {
	if Site.Row != record.SourceStoryGraph || Site.Take != record.SourceStoryGraphTake {
		t.Errorf("site = %+v", Site)
	}
}

func TestAFormatBecomesOneOfOurFormats(t *testing.T) {
	for listed, want := range map[string]reading.Format{
		"hardcover": reading.FormatPrint,
		"paperback": reading.FormatPrint,
		"digital":   reading.FormatEBook,
		"audio":     reading.FormatAudio,
		"":          reading.FormatUnknown,
	} {
		if got := parseOne(t, fields{title: "T", authors: "A", status: "read", format: listed}).Format; got != want {
			t.Errorf("%q: format = %q, want %q", listed, got, want)
		}
	}
}

func TestTheISBNColumnYieldsAnISBN13OrNothing(t *testing.T) {
	for listed, want := range map[string]string{
		"951200755X":      "9789512007554",
		"9789512007555":   "",
		"b9-512-007-55-4": "",
		"b2f0c1d2-uid":    "",
		"":                "",
	} {
		if got := parseOne(t, fields{title: "T", authors: "A", status: "read", isbn: listed}).ISBN; got != want {
			t.Errorf("%q: isbn = %q, want %q", listed, got, want)
		}
	}
}

func TestAStatusBecomesAShelf(t *testing.T) {
	for status, want := range map[string]reading.Shelf{
		"to-read":           reading.ShelfWant,
		"currently-reading": reading.ShelfReading,
		"read":              reading.ShelfRead,
		"did-not-finish":    reading.ShelfDropped,
		"":                  reading.ShelfNone,
	} {
		if got := parseOne(t, fields{title: "T", authors: "A", status: status}).Shelf; got != want {
			t.Errorf("%q: shelf = %q, want %q", status, got, want)
		}
	}
}

func TestQuarterStarsAndSlashDatesAreKept(t *testing.T) {
	book := parseOne(t, fields{title: "T", authors: "A", status: "read", rating: "4.25", added: "2026/01/02", lastRead: "2026/02/22"})
	if book.Rating == nil || *book.Rating != 4.25 {
		t.Errorf("rating = %v", book.Rating)
	}
	if book.DateAdded != "2026-01-02" || book.LastRead != "2026-02-22" {
		t.Errorf("dates = %q, %q", book.DateAdded, book.LastRead)
	}
}

func TestBlankRatingAndDatesStayEmpty(t *testing.T) {
	book := parseOne(t, fields{title: "T", authors: "A", status: "to-read"})
	if book.Rating != nil || book.DateAdded != "" || book.LastRead != "" {
		t.Errorf("book = %+v", book)
	}
}

func TestTranslatorsComeFromContributorsAndNarratorsAreLeftOut(t *testing.T) {
	book := parseOne(t, fields{title: "T", authors: "Albert Camus, Jane Roe", contributors: "Inka Parpola (Translator), X (Narrator)", status: "read"})
	if want := []string{"Inka Parpola"}; !reflect.DeepEqual(book.Translators, want) {
		t.Errorf("translators = %v", book.Translators)
	}
	if want := []string{"Albert Camus", "Jane Roe"}; !reflect.DeepEqual(book.Authors, want) {
		t.Errorf("authors = %v", book.Authors)
	}
}

func TestANameBothAuthorAndTranslatorStaysOnlyAnAuthor(t *testing.T) {
	book := parseOne(t, fields{title: "T", authors: "Kari Hotakainen", contributors: "Kari Hotakainen (Translator)", status: "read"})
	if len(book.Translators) != 0 || !reflect.DeepEqual(book.Authors, []string{"Kari Hotakainen"}) {
		t.Errorf("book = %+v", book)
	}
}

func TestTheReviewStaysAsReceived(t *testing.T) {
	review := "<div>Loistavia<br>esseitä</div>"
	if got := parseOne(t, fields{title: "T", authors: "A", status: "read", review: review}).Review; got != review {
		t.Errorf("review = %q", got)
	}
}

func TestAByteOrderMarkIsAccepted(t *testing.T) {
	got, err := ParseExport([]byte("\xef\xbb\xbf" + header + fields{title: "T", authors: "A", status: "read"}.line()))
	if err != nil || len(got) != 1 || got[0].Title != "T" {
		t.Errorf("got %v, %v", got, err)
	}
}

func TestColumnsAreFoundByNameAndOnlyThreeAreRequired(t *testing.T) {
	got, err := ParseExport([]byte("Read Status,Authors,Title\nread,A,T\n"))
	if err != nil || len(got) != 1 || got[0].Title != "T" || got[0].Shelf != reading.ShelfRead {
		t.Errorf("got %v, %v", got, err)
	}
}

func TestAFileMissingARequiredColumnIsNotAnExport(t *testing.T) {
	for _, file := range []string{
		"Authors,Read Status\nA,read\n",
		"Title,Read Status\nT,read\n",
		"Title,Authors\nT,A\n",
		"",
	} {
		if _, err := ParseExport([]byte(file)); !errors.Is(err, ErrNotAnExport) {
			t.Errorf("%q: err = %v", file, err)
		}
	}
}

func TestAHeaderOnlyFileIsEmpty(t *testing.T) {
	if _, err := ParseExport([]byte(header)); !errors.Is(err, ErrEmptyExport) {
		t.Errorf("err = %v", err)
	}
}

func TestABadRowFailsTheWholeFileNamingTheRow(t *testing.T) {
	cases := map[string]string{
		"unknown status": header + fields{title: "Good", authors: "A", status: "read"}.line() + fields{title: "Rutto", authors: "A", status: "abandoned"}.line(),
		"bad rating":     header + fields{title: "Good", authors: "A", status: "read"}.line() + fields{title: "Rutto", authors: "A", status: "read", rating: "lots"}.line(),
		"nan rating":     header + fields{title: "Good", authors: "A", status: "read"}.line() + fields{title: "Rutto", authors: "A", status: "read", rating: "NaN"}.line(),
		"inf rating":     header + fields{title: "Good", authors: "A", status: "read"}.line() + fields{title: "Rutto", authors: "A", status: "read", rating: "Inf"}.line(),
		"negative":       header + fields{title: "Good", authors: "A", status: "read"}.line() + fields{title: "Rutto", authors: "A", status: "read", rating: "-1"}.line(),
		"over five":      header + fields{title: "Good", authors: "A", status: "read"}.line() + fields{title: "Rutto", authors: "A", status: "read", rating: "5.25"}.line(),
		"not a quarter":  header + fields{title: "Good", authors: "A", status: "read"}.line() + fields{title: "Rutto", authors: "A", status: "read", rating: "3.1"}.line(),
		"bad date":       header + fields{title: "Good", authors: "A", status: "read"}.line() + fields{title: "Rutto", authors: "A", status: "read", added: "22.2.2026"}.line(),
		"cut short":      header + fields{title: "Good", authors: "A", status: "read"}.line() + "Rutto,Albert Camus\n",
	}
	for name, file := range cases {
		got, err := ParseExport([]byte(file))
		if err == nil {
			t.Errorf("%s: no error", name)
			continue
		}
		if got != nil {
			t.Errorf("%s: partial result %v", name, got)
		}
		if !strings.Contains(err.Error(), "row 3") || !strings.Contains(err.Error(), "Rutto") {
			t.Errorf("%s: error does not name the row: %v", name, err)
		}
	}
}
