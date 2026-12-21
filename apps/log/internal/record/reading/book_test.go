package reading

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
)

func TestABookClaimReadsAsItsFields(t *testing.T) {
	rating := 4.25
	cases := []struct {
		source string
		claim  any
		want   map[string]any
	}{
		{record.SourceStoryGraph,
			BookSiteRow{Title: "Rutto", ISBN: "9789511111111", Format: FormatPrint, Authors: []string{"Albert Camus"}, Translators: []string{"Juha Mannerkorpi"}},
			map[string]any{"title": "Rutto", "isbn": "9789511111111", "format": "print", "authors": []string{"Albert Camus"}, "translators": []string{"Juha Mannerkorpi"}}},
		{record.SourceStoryGraphTake,
			BookSiteTake{Shelf: ShelfRead, ShelfSince: "2026-12-20", Rating: &rating, Review: "good", LastRead: "2026-12-19", DateAdded: "2026-01-02"},
			map[string]any{"shelf": "read", "shelf_since": "2026-12-20", "rating": 4.25, "review": "good", "last_read": "2026-12-19", "date_added": "2026-01-02"}},
		{record.SourceStoryGraphTake,
			BookSiteTake{Shelf: ShelfNone, DateAdded: "2026-01-02"},
			map[string]any{"shelf": "none", "date_added": "2026-01-02"}},
		{record.SourceBookEdition,
			BookEdition{Title: "Rutto", Translators: []string{"Juha Mannerkorpi"}, Publisher: "Otava", Year: "1948", Pages: 299, ISBN: "9789511111111", Format: FormatPrint, Language: "fi", ChosenOn: EditionFromFinna},
			map[string]any{"title": "Rutto", "translators": []string{"Juha Mannerkorpi"}, "publisher": "Otava", "published": "1948", "pages": int64(299), "isbn": "9789511111111", "format": "print", "language": "fi", "chosen_on": "finna"}},
		{record.SourceBookEdition,
			BookEdition{Title: "Rutto", ChosenOn: EditionTyped},
			map[string]any{"title": "Rutto", "chosen_on": "typed"}},
		{record.SourceBookCredits,
			BookCredits{Main: "Edgar Allan Poe", With: []string{"Niilo Idman"}, SettledBy: SettledByAP},
			map[string]any{"authors": []string{"Edgar Allan Poe", "Niilo Idman"}, "main": "Edgar Allan Poe", "with": []string{"Niilo Idman"}, "settled_by": "ap"}},
		{record.SourceBookVersion,
			BookVersion{Work: "book-work:w1", Contains: []string{"book-work:w2"}, ReadIn: "storygraph:k9"},
			map[string]any{"work": "book-work:w1", "contains": []string{"book-work:w2"}, "read_in": "storygraph:k9"}},
		{record.SourceMainVersion,
			MainVersion{Book: "storygraph:k1", ChosenBy: MainByFirstRating},
			map[string]any{"book": "storygraph:k1", "chosen_by": "first-rating"}},
		{record.SourceBookWork, BookWork{Title: "The Plague"}, map[string]any{"title": "The Plague"}},
		{record.SourceWikidata,
			WikidataWork{EnglishTitle: "The Plague", OriginalTitle: "La peste", FirstYear: "1947"},
			map[string]any{"english_title": "The Plague", "original_title": "La peste", "first_published": "1947"}},
		{record.SourceFinnaTitle, FinnaTitle{OriginalTitle: "La peste"}, map[string]any{"original_title": "La peste"}},
		{record.SourceOpenLibrary, OpenLibraryWork{FirstYear: "1947"}, map[string]any{"first_published": "1947"}},
		{record.SourceAuthorName, AuthorName{Name: "Albert Camus"}, map[string]any{"title": "Albert Camus"}},
		{record.SourceWikidataAuthor,
			WikidataAuthor{Name: "Albert Camus", Born: "1913-11-07", Died: "1960-01-04", Country: "France"},
			map[string]any{"title": "Albert Camus", "born": "1913-11-07", "died": "1960-01-04", "country": "France"}},
	}
	for _, c := range cases {
		raw, err := json.Marshal(c.claim)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Read(c.source, raw)
		if err != nil {
			t.Fatalf("%s: %v", c.source, err)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s reads as %#v, want %#v", c.source, got, c.want)
		}
	}
}

func TestAFinnaRecordIsReadAsReceived(t *testing.T) {
	got, err := Read(record.SourceFinna, json.RawMessage(`{"id":"helmet.1","title":"Rutto","isbns":["951-1-11111-1 (sid.)"],"publishers":["Otava"]}`))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"record_id": "helmet.1", "title": "Rutto", "isbns": []string{"951-1-11111-1 (sid.)"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("finna reads as %#v, want %#v", got, want)
	}
}

func TestCreditsWithoutAMainAuthorAreNotRead(t *testing.T) {
	if values, err := Read(record.SourceBookCredits, json.RawMessage(`{"main":"","with":["Niilo Idman"],"settledBy":"import"}`)); err == nil {
		t.Errorf("read as %v", values)
	}
}
