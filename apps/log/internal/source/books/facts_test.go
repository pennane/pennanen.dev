package books_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/books"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/finna"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/syncs"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/wikidata"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

const (
	ruttoOf2009ISBN = "9789511242192"
	crimeAudioISBN  = "9789511390053"
	ravenISBN       = "9789510183212"
)

const (
	ruttoOf2009 = `{"id":"anders.0c476c4a","title":"Rutto","year":"2009","publishers":["Otava"],"isbns":["978-951-1-24219-2"],
		"uniformTitles":["La peste"],"physicalDescriptions":["413 s."],"languages":["fin"],"formats":[{"value":"1/Book/Book/"}],
		"nonPresenterAuthors":[{"name":"Camus, Albert","role":"kirjoittaja"},{"name":"Mannerkorpi, Juha","role":"kääntäjä"}]}`
	crimeAudio = `{"id":"jykdok.2238540","title":"Rikos ja rangaistus","year":"2020","publishers":["Otava"],"isbns":["978-951-1-39005-3 MP3"],
		"uniformTitles":["Prestuplenije i nakazanije. Suomi"],"physicalDescriptions":["1 verkkoaineisto (24 h 17 min)"],"languages":["fin"],
		"nonPresenterAuthors":[{"name":"Dostojevski, Fjodor","role":"kirjoittaja"},{"name":"Kuukasjärvi, Olli","role":"kääntäjä"}]}`
	ravenWithRolelessPeople = `{"id":"raven.1","title":"Korppi ja kultakuoriainen ja muita kertomuksia","year":"1992","publishers":["WSOY"],
		"isbns":["951-0-18321-0"],"uniformTitles":[],"languages":["fin"],
		"nonPresenterAuthors":[{"name":"Poe, Edgar Allan"},{"name":"Vuorisalo, Pauli"},{"name":"Werner Söderström osakeyhtiö"}]}`
)

var (
	thePlague = wikidata.Work{ID: "Q207516", AuthorID: "Q34670", EnglishTitle: "The Plague", OriginalTitle: "La peste", FirstYear: "1947", Titles: []string{"The Plague", "La peste", "Rutto"}, Sitelinks: 90}
	theFall   = wikidata.Work{ID: "Q1217584", AuthorID: "Q34670", EnglishTitle: "The Fall", OriginalTitle: "La Chute", FirstYear: "1956", Titles: []string{"The Fall", "La Chute", "Putoaminen"}, Sitelinks: 40}
	theCrime  = wikidata.Work{ID: "Q165318", AuthorID: "Q991", EnglishTitle: "Crime and Punishment", OriginalTitle: "Преступленіе и наказаніе", FirstYear: "1866", Titles: []string{"Crime and Punishment", "Преступленіе и наказаніе", "Rikos ja rangaistus"}, Sitelinks: 110}

	camus      = wikidata.Person{ID: "Q34670", Name: "Albert Camus", Born: "1913", Died: "1960", Country: "France"}
	dostoevsky = wikidata.Person{ID: "Q991", Name: "Fyodor Dostoevsky", Born: "1821", Died: "1881", Country: "Russian Empire"}
)

type finnaShelf struct {
	records map[string][]string
	broken  error
	asked   []string
	during  func()
}

func (f *finnaShelf) ByISBN(_ context.Context, isbn13 string) ([]finna.Record, error) {
	f.asked = append(f.asked, isbn13)
	if f.during != nil {
		f.during()
	}
	if f.broken != nil {
		return nil, f.broken
	}
	records := []finna.Record{}
	for _, stored := range f.records[isbn13] {
		var r finna.Record
		if err := json.Unmarshal([]byte(stored), &r); err != nil {
			return nil, err
		}
		records = append(records, r)
	}
	return records, nil
}

type wikidataShelf struct {
	people        map[string][]string
	works         []wikidata.Work
	details       []wikidata.Person
	broken        error
	detailsBroken error
	asked         [][]string
	during        func()
}

func (w *wikidataShelf) Authors(_ context.Context, names []string) (map[string][]string, error) {
	w.asked = append(w.asked, names)
	found := map[string][]string{}
	for _, name := range names {
		if ids := w.people[name]; len(ids) > 0 {
			found[name] = ids
		}
	}
	return found, w.broken
}

func (w *wikidataShelf) WorksOf(_ context.Context, authorIDs []string) ([]wikidata.Work, error) {
	if w.during != nil {
		w.during()
	}
	return slices.DeleteFunc(slices.Clone(w.works), func(work wikidata.Work) bool { return !slices.Contains(authorIDs, work.AuthorID) }), w.broken
}

func (w *wikidataShelf) AuthorDetails(_ context.Context, authorIDs []string) (map[string]wikidata.Person, error) {
	people := map[string]wikidata.Person{}
	for _, person := range w.details {
		if slices.Contains(authorIDs, person.ID) {
			people[person.ID] = person
		}
	}
	return people, w.detailsBroken
}

type yearShelf struct {
	years  map[string]string
	broken error
	asked  []string
}

func (y *yearShelf) FirstYear(_ context.Context, title, author string) (string, error) {
	y.asked = append(y.asked, title)
	return y.years[title+" by "+author], y.broken
}

type catalogues struct {
	finna       finnaShelf
	wikidata    wikidataShelf
	openLibrary yearShelf
	waits       []time.Duration
}

func knownCatalogues() *catalogues {
	return &catalogues{
		finna: finnaShelf{records: map[string][]string{ruttoOf2009ISBN: {ruttoOf2009}, crimeAudioISBN: {crimeAudio}, ravenISBN: {ravenWithRolelessPeople}}},
		wikidata: wikidataShelf{
			people:  map[string][]string{"Albert Camus": {"Q34670"}, "Fyodor Dostoevsky": {"Q991"}, "Fedor Dostojevski": {"Q991"}},
			works:   []wikidata.Work{thePlague, theFall, theCrime},
			details: []wikidata.Person{camus, dostoevsky},
		},
		openLibrary: yearShelf{years: map[string]string{}},
	}
}

func strangersToWikidata() *catalogues {
	c := knownCatalogues()
	c.wikidata.people = nil
	return c
}

func (l *library) factsFrom(c *catalogues) *books.Facts {
	return &books.Facts{
		Store: l.store, Finna: &c.finna, Wikidata: &c.wikidata, OpenLibrary: &c.openLibrary, Sites: []books.Site{bookSite},
		Wait: func(_ context.Context, d time.Duration) error { c.waits = append(c.waits, d); return nil },
	}
}

func (l *library) learns(c *catalogues) syncs.Report {
	l.t.Helper()
	run, err := syncs.New(l.ctx, books.FactsSyncName, books.AuthorProposer.Source, l.factsFrom(c).Work, l.store, nil)
	if err != nil {
		l.t.Fatal(err)
	}
	report := run.Run(l.ctx)
	if report.State != syncs.Succeeded {
		l.t.Fatalf("facts: %+v", report)
	}
	return report
}

func (l *library) learnsWithoutProblems(c *catalogues) {
	l.t.Helper()
	if report := l.learns(c); len(report.Problems) != 0 {
		l.t.Errorf("problems = %v", report.Problems)
	}
}

func (l *library) workOf(book store.ItemView) store.ItemView {
	l.t.Helper()
	for _, relation := range book.Relations {
		if relation.Type == kind.LinkVersionOf && relation.FromID == book.ID {
			return l.view(relation.ToID)
		}
	}
	l.t.Fatalf("%v has no work", book.Verdicts.Values[kind.FieldTitle])
	return store.ItemView{}
}

func (l *library) wantTitles(title, english, original, year string) {
	l.t.Helper()
	values := l.book(title).Verdicts.Values
	for field, want := range map[string]string{kind.FieldEnglishTitle: english, kind.FieldOriginalTitle: original, kind.FieldFirstYear: year} {
		if got, _ := values[field].(string); got != want {
			l.t.Errorf("%s of %s = %q, want %q", field, title, got, want)
		}
	}
}

func (l *library) wantWorkSlug(title, want string) {
	l.t.Helper()
	if got := l.workOf(l.book(title)).Slug; got != want {
		l.t.Errorf("the work of %s is at %q, want %q", title, got, want)
	}
}

func (l *library) wantAuthors(title string, want ...string) {
	l.t.Helper()
	got, _ := l.book(title).Verdicts.Values["authors"].([]string)
	if !slices.Equal(got, want) {
		l.t.Errorf("authors of %s = %v, want %v", title, got, want)
	}
}

func (l *library) show(title string) {
	l.t.Helper()
	public := store.Public
	l.change(l.book(title).ID, store.EntryChange{Visibility: &public})
}

func (l *library) hide(title string) {
	l.t.Helper()
	private := store.Private
	l.change(l.book(title).ID, store.EntryChange{Visibility: &private})
}

func read(title, isbn string, authors ...string) books.ShelvedBook {
	return on(reading.ShelfRead, withISBN(shelved(title, authors...), isbn))
}

func problemNaming(report syncs.Report, parts ...string) bool {
	return slices.ContainsFunc(report.Problems, func(problem string) bool {
		return !slices.ContainsFunc(parts, func(part string) bool { return !strings.Contains(problem, part) })
	})
}

func TestFactsGiveABookItsTitlesAndItsAuthorDetails(t *testing.T) {
	l := openLibrary(t)
	l.imports(read("Rutto", ruttoOf2009ISBN, "Albert Camus"))

	l.learnsWithoutProblems(knownCatalogues())

	l.wantTitles("Rutto", "The Plague", "La peste", "1947")
	l.wantWorkSlug("Rutto", "the-plague")
	values := l.author("Albert Camus").Verdicts.Values
	if values["born"] != "1913" || values["died"] != "1960" || values["country"] != "France" {
		t.Errorf("Camus = %v", values)
	}
	if edition := l.edition(l.book("Rutto").ID); edition.Title != "" {
		t.Errorf("a guessed edition became %+v", edition)
	}
	if publisher, shown := l.book("Rutto").Verdicts.Values["publisher"]; shown {
		t.Errorf("a guessed edition shows its publisher %v", publisher)
	}
}

func TestFactsLearnedTwiceChangeNothingAndAskFinnaNothing(t *testing.T) {
	l := openLibrary(t)
	c := knownCatalogues()
	c.wikidata.people["Franz Kafka"] = []string{"Q905"}
	c.openLibrary.years["Walden by Henry Thoreau"] = "1854"
	l.imports(plagueRow, on(reading.ShelfWant, shelved("Rikos ja rangaistus", "Fedor Dostojevski")), read("Oikeusjuttu", "", "Franz Kafka"),
		read("Walden", "9780141395166", "Henry Thoreau"), read("Kertomukset", "", "A. Author"), read("Kertomukset", "", "B. Author"))
	l.imports(read("Rutto", ruttoOf2009ISBN, "Albert Camus"), on(reading.ShelfWant, shelved("Rikos ja rangaistus", "Fedor Dostojevski")), read("Oikeusjuttu", "", "Franz Kafka"),
		read("Walden", "9780141395166", "Henry Thoreau"), read("Kertomukset", "", "A. Author"), read("Kertomukset", "", "B. Author"))
	l.learns(c)
	if len(l.heldRows()) != 0 || l.edition(l.book("Rutto").ID).Pages != 413 {
		t.Fatalf("the first run left %v held and the edition %+v", l.heldRows(), l.edition(l.book("Rutto").ID))
	}
	l.backdateEveryClaim()
	before := l.everythingStored()
	c.finna.asked = nil

	l.learnsWithoutProblems(c)

	l.wantStored(before)
	if slices.Contains(c.finna.asked, ruttoOf2009ISBN) {
		t.Errorf("finna was asked again: %v", c.finna.asked)
	}
}

func TestAHeldSwapOfTheSameWorkSettlesWithoutAp(t *testing.T) {
	l := openLibrary(t)
	l.imports(plagueRow)
	plague := l.book("The Plague").ID
	l.chooseEdition(plague, reading.BookEdition{Title: "The Plague", ISBN: camusISBN, Publisher: "Penguin", ChosenOn: reading.EditionTyped})
	l.backdateEveryClaim()
	l.imports(read("Rutto", ruttoOf2009ISBN, "Albert Camus"))
	if len(l.heldRows()) != 1 {
		t.Fatalf("held = %+v", l.heldRows())
	}

	report := l.learns(knownCatalogues())

	if len(l.heldRows()) != 0 || len(l.items(kind.Book)) != 1 {
		t.Fatalf("held %+v, books %v", l.heldRows(), l.titles(kind.Book))
	}
	if l.book("Rutto").ID != plague {
		t.Error("the row went to another entry")
	}
	if !problemNaming(report, "Rutto", "edition", "gave way") {
		t.Errorf("problems = %v, want one saying ap's edition gave way", report.Problems)
	}
	want := reading.BookEdition{Title: "Rutto", Translators: []string{"Juha Mannerkorpi"}, Publisher: "Otava", Year: "2009", Pages: 413, ISBN: ruttoOf2009ISBN, Format: reading.FormatPrint, ChosenOn: reading.EditionFromBookSite}
	if got := l.edition(plague); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("edition = %+v, want %+v", got, want)
	}
}

func TestAHeldSwapSettledHereIsDatedTheDayItWasHeld(t *testing.T) {
	l := openLibrary(t)
	l.imports(on(reading.ShelfWant, withISBN(shelved("The Plague", "Albert Camus"), camusISBN)))
	l.day = "2026-12-05"
	l.imports(read("Rutto", ruttoOf2009ISBN, "Albert Camus"))
	l.day = "2026-12-09"

	l.learnsWithoutProblems(knownCatalogues())

	l.wantStatus(l.book("Rutto"), kind.Read, record.SourceStoryGraph, "2026-12-05")
	l.wantDecided(l.author("Albert Camus"), kind.Read, books.RuleAuthorsBooks)
}

func TestAHeldRowThatIsNotSurelyTheSameWorkStaysHeld(t *testing.T) {
	for name, c := range map[string]struct {
		held   string
		change func(c *catalogues)
	}{
		"another work by the same author": {"Putoaminen", func(*catalogues) {}},
		"a title nobody knows":            {"Ruton aika", func(*catalogues) {}},
		"a title two works share": {"Rutto", func(c *catalogues) {
			c.wikidata.works = append(c.wikidata.works, wikidata.Work{ID: "Q5", AuthorID: "Q34670", Titles: []string{"Rutto"}, Sitelinks: 1})
		}},
		"wikidata is down": {"Rutto", func(c *catalogues) { c.wikidata.broken = wikidata.ErrBusy }},
	} {
		t.Run(name, func(t *testing.T) {
			l := openLibrary(t)
			l.imports(plagueRow)
			l.imports(read(c.held, "", "Albert Camus"))
			from := knownCatalogues()
			c.change(from)

			l.learns(from)

			if len(l.heldRows()) != 1 || !slices.Equal(l.titles(kind.Book), []string{"The Plague"}) {
				t.Errorf("held %d, books %v", len(l.heldRows()), l.titles(kind.Book))
			}
		})
	}
}

func TestAnEditionSwappedOnTheSiteGainsFinnasDetails(t *testing.T) {
	l := openLibrary(t)
	c := knownCatalogues()
	l.imports(read("Rutto", ruttoISBN, "Albert Camus"))
	l.learns(c)
	l.imports(read("Rutto", ruttoOf2009ISBN, "Albert Camus"))

	l.learnsWithoutProblems(c)

	edition := l.edition(l.book("Rutto").ID)
	if edition.Publisher != "Otava" || edition.Pages != 413 || edition.Year != "2009" || !slices.Equal(edition.Translators, []string{"Juha Mannerkorpi"}) || edition.ChosenOn != reading.EditionFromBookSite {
		t.Errorf("edition = %+v", edition)
	}
}

func TestAnEditionApChoseIsNotFilledIn(t *testing.T) {
	l := openLibrary(t)
	l.imports(read("Rutto", ruttoOf2009ISBN, "Albert Camus"))
	chosen := reading.BookEdition{Title: "Rutto", ISBN: ruttoOf2009ISBN, Pages: 1, ChosenOn: reading.EditionTyped}
	l.chooseEdition(l.book("Rutto").ID, chosen)

	l.learnsWithoutProblems(knownCatalogues())

	if got := l.edition(l.book("Rutto").ID); fmt.Sprint(got) != fmt.Sprint(chosen) {
		t.Errorf("edition = %+v", got)
	}
}

func TestAChangedISBNAsksFinnaAgainAndTheOldRecordIsNotUsed(t *testing.T) {
	l := openLibrary(t)
	c := knownCatalogues()
	l.imports(read("Rutto", ruttoOf2009ISBN, "Albert Camus"))
	l.learns(c)
	l.imports(read("Rutto", ruttoISBN, "Albert Camus"))
	c.finna.asked = nil

	l.learnsWithoutProblems(c)

	if !slices.Equal(c.finna.asked, []string{ruttoISBN}) {
		t.Errorf("asked %v", c.finna.asked)
	}
	if edition := l.edition(l.book("Rutto").ID); edition.Publisher != "" || edition.Pages != 0 {
		t.Errorf("the old record's details are on the new edition: %+v", edition)
	}
}

func TestRecordsThatDisagreeOnTheirTitleGiveOnlyTheBooksOwn(t *testing.T) {
	stranger := strings.ReplaceAll(strings.ReplaceAll(ruttoOf2009, `"Rutto"`, `"Kuoleman nimi"`), `"La peste"`, `"The name of the game is death"`)
	ruttoWithoutItsOriginal := strings.ReplaceAll(ruttoOf2009, `"La peste"`, ``)
	otherWriter := strings.ReplaceAll(stranger, "Camus, Albert", "Fearing, Kenneth")
	for name, c := range map[string]struct {
		records   []string
		original  string
		publisher any
	}{
		"one is the book's own":                      {[]string{strings.ReplaceAll(stranger, "Otava", "Gummerus"), ruttoOf2009}, "La peste", "Otava"},
		"the book's own has no original title":       {[]string{ruttoWithoutItsOriginal, strings.ReplaceAll(otherWriter, "Otava", "Gummerus")}, "", "Otava"},
		"two of the same writer, neither the book's": {[]string{stranger, strings.ReplaceAll(stranger, "Kuoleman nimi", "Marsilaiset")}, "", nil},
		"a lone stranger":                            {[]string{otherWriter}, "", nil},
		"the title is only on the poorer record":     {[]string{ruttoWithoutItsOriginal, strings.ReplaceAll(strings.ReplaceAll(ruttoOf2009, `"413 s."`, ``), `"2009"`, `""`)}, "La peste", "Otava"},
		"the book's own disagree on the original":    {[]string{ruttoOf2009, strings.ReplaceAll(ruttoOf2009, "La peste", "La chute")}, "", nil},
		"another heading of the writer's one record": {[]string{strings.ReplaceAll(ruttoOf2009, `"title":"Rutto"`, `"title":"Musta surma"`)}, "La peste", "Otava"},
	} {
		t.Run(name, func(t *testing.T) {
			l := openLibrary(t)
			from := knownCatalogues()
			from.wikidata.people = nil
			l.imports(read("Rutto", ruttoISBN, "Albert Camus"))
			l.imports(read("Rutto", ruttoOf2009ISBN, "Albert Camus"))
			from.finna.records[ruttoOf2009ISBN] = c.records

			l.learnsWithoutProblems(from)

			l.wantTitles("Rutto", "", c.original, "")
			if got := l.book("Rutto").Verdicts.Values["publisher"]; got != c.publisher {
				t.Errorf("publisher = %v, want %v", got, c.publisher)
			}
		})
	}
}

func TestABookMatchesThroughFinnasOriginalTitle(t *testing.T) {
	l := openLibrary(t)
	c := knownCatalogues()
	c.wikidata.works = []wikidata.Work{{ID: "Q207516", AuthorID: "Q34670", EnglishTitle: "The Plague", OriginalTitle: "La peste", FirstYear: "1947", Titles: []string{"The Plague", "La peste"}}}
	l.imports(read("Rutto", ruttoOf2009ISBN, "Albert Camus"))

	l.learnsWithoutProblems(c)

	l.wantTitles("Rutto", "The Plague", "La peste", "1947")
}

func TestTwoWorksFittingOneBook(t *testing.T) {
	work := func(id string, sitelinks int, titles ...string) wikidata.Work {
		return wikidata.Work{ID: id, AuthorID: "Q34670", EnglishTitle: id, Titles: titles, Sitelinks: sitelinks}
	}
	for name, c := range map[string]struct {
		works   []wikidata.Work
		english string
	}{
		"the better known one on the heading":  {[]wikidata.Work{work("Q1", 3, "Rutto"), work("Q2", 90, "Rutto")}, "Q2"},
		"equally known on the heading":         {[]wikidata.Work{work("Q1", 3, "Rutto"), work("Q2", 3, "Rutto")}, ""},
		"two on the original title":            {[]wikidata.Work{work("Q1", 3, "La peste"), work("Q2", 90, "La peste")}, ""},
		"the heading goes before the original": {[]wikidata.Work{work("Q1", 3, "Rutto"), work("Q2", 90, "La peste")}, "Q1"},
	} {
		t.Run(name, func(t *testing.T) {
			l := openLibrary(t)
			from := knownCatalogues()
			from.wikidata.works = c.works
			l.imports(read("Rutto", ruttoOf2009ISBN, "Albert Camus"))

			l.learnsWithoutProblems(from)

			l.wantTitles("Rutto", c.english, "La peste", "")
		})
	}
}

func TestASubtitleNamingOnlyTheSortOfBookIsNoPartOfTheTitle(t *testing.T) {
	l := openLibrary(t)
	c := knownCatalogues()
	l.imports(read("Rutto : kuunnelma", "", "Albert Camus"), read("The Fall: Messiah", "", "Albert Camus"))

	l.learnsWithoutProblems(c)

	l.wantTitles("Rutto : kuunnelma", "The Plague", "La peste", "1947")
	l.wantTitles("The Fall: Messiah", "", "", "")
}

func TestTwoBooksFoundToBeOneWorkShareItAndStayTwoEntries(t *testing.T) {
	l := openLibrary(t)
	l.imports(plagueRow, read("Rutto", ruttoOf2009ISBN, "Albert Camus"))

	l.learnsWithoutProblems(knownCatalogues())

	rutto, plague := l.book("Rutto"), l.book("The Plague")
	if l.workOf(rutto).ID != l.workOf(plague).ID || rutto.ID == plague.ID {
		t.Errorf("works %d and %d of books %d and %d", l.workOf(rutto).ID, l.workOf(plague).ID, rutto.ID, plague.ID)
	}
	l.wantTitles("Rutto", "The Plague", "La peste", "1947")
	l.wantTitles("The Plague", "The Plague", "La peste", "1947")
	if len(l.items(kind.Work)) != 1 {
		t.Errorf("works = %v", l.titles(kind.Work))
	}
}

func TestJoinedVersionsEndUpWithTheSameCredits(t *testing.T) {
	byCatalogue := reading.BookCredits{Main: "Albert Camus", With: []string{"Someone Else"}, SettledBy: reading.SettledByCatalogue}
	byAp := reading.BookCredits{Main: "Albert Camus", With: []string{"A Friend"}, SettledBy: reading.SettledByAP}
	for name, c := range map[string]struct {
		plague, rutto *reading.BookCredits
		mainIsRutto   string
		want          []string
		gaveWay       string
	}{
		"ap's before the catalogue's":       {&byCatalogue, &byAp, "", []string{"Albert Camus", "A Friend"}, ""},
		"the catalogue's before the import": {nil, &byCatalogue, "", []string{"Albert Camus", "Someone Else"}, ""},
		"the main version's between equals": {&reading.BookCredits{Main: "Albert Camus", SettledBy: reading.SettledByAP}, &byAp, "Rutto", []string{"Albert Camus", "A Friend"}, "The Plague"},
	} {
		t.Run(name, func(t *testing.T) {
			l := openLibrary(t)
			l.imports(plagueRow, read("Rutto", "", "Albert Camus"))
			for title, credits := range map[string]*reading.BookCredits{"The Plague": c.plague, "Rutto": c.rutto} {
				if credits == nil {
					continue
				}
				if err := l.store.SetCredits(l.ctx, l.book(title).ID, *credits); err != nil {
					t.Fatal(err)
				}
			}
			if c.mainIsRutto != "" {
				tier := "a"
				l.change(l.book(c.mainIsRutto).ID, store.EntryChange{Scores: map[string]*string{kind.Prestige: &tier}})
			}

			report := l.learns(knownCatalogues())

			if c.gaveWay == "" && len(report.Problems) != 0 || c.gaveWay != "" && (len(report.Problems) != 1 || !problemNaming(report, c.gaveWay, "gave way")) {
				t.Errorf("problems = %v, want one naming %q", report.Problems, c.gaveWay)
			}
			if l.workOf(l.book("Rutto")).ID != l.workOf(l.book("The Plague")).ID {
				t.Fatal("the two did not become one work")
			}
			l.wantAuthors("Rutto", c.want...)
			l.wantAuthors("The Plague", c.want...)
		})
	}
}

func (l *library) separate(title string) {
	l.t.Helper()
	if err := l.store.AnswerNoMatch(l.ctx, l.workOf(l.book(title)).ID, record.SourceWikidata); err != nil {
		l.t.Fatal(err)
	}
}

func TestAWorkApKeptSeparateIsNeverMatchedOrJoined(t *testing.T) {
	l := openLibrary(t)
	l.imports(plagueRow, read("Rutto", ruttoOf2009ISBN, "Albert Camus"))
	l.separate("Rutto")

	for range 2 {
		l.learnsWithoutProblems(knownCatalogues())
		if l.workOf(l.book("Rutto")).ID == l.workOf(l.book("The Plague")).ID {
			t.Fatal("ap's separate work was joined")
		}
		l.wantTitles("Rutto", "", "La peste", "")
		l.wantTitles("The Plague", "The Plague", "La peste", "1947")
	}
}

func TestASeparationMadeWhileWikidataAnswersHolds(t *testing.T) {
	l := openLibrary(t)
	c := knownCatalogues()
	l.imports(plagueRow, read("Rutto", "", "Albert Camus"))
	c.wikidata.during = func() { l.separate("Rutto") }

	l.learnsWithoutProblems(c)

	if l.workOf(l.book("Rutto")).ID == l.workOf(l.book("The Plague")).ID {
		t.Error("a work ap separated meanwhile was joined")
	}
}

func TestCataloguesAreAskedWithoutHoldingTheBooks(t *testing.T) {
	l := openLibrary(t)
	c := knownCatalogues()
	l.imports(read("Rutto", ruttoOf2009ISBN, "Albert Camus"))
	writeMeanwhile := func() {
		done := make(chan struct{})
		go func() {
			defer close(done)
			release := l.store.HoldBooks()
			defer release()
			l.dismiss(l.book("Rutto").ID)
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("the books were held while a catalogue was asked")
		}
	}
	c.finna.during = writeMeanwhile
	c.wikidata.during = writeMeanwhile

	l.learns(c)

	if len(c.finna.asked) != 1 {
		t.Errorf("asked %v", c.finna.asked)
	}
}

func TestAnAnswerForAnISBNTheBookNoLongerHasIsDropped(t *testing.T) {
	l := openLibrary(t)
	c := knownCatalogues()
	c.wikidata.people = nil
	l.imports(read("Rutto", ruttoOf2009ISBN, "Albert Camus"))
	c.finna.during = func() { l.imports(read("Rutto", ruttoISBN, "Albert Camus")) }

	l.learnsWithoutProblems(c)

	l.wantTitles("Rutto", "", "", "")
}

func TestApsTitleBeatsWikidatas(t *testing.T) {
	l := openLibrary(t)
	l.imports(read("Rutto", ruttoOf2009ISBN, "Albert Camus"))
	if err := l.store.ChangeOverride(l.ctx, l.workOf(l.book("Rutto")).ID, map[string]any{kind.FieldEnglishTitle: "Plague"}); err != nil {
		t.Fatal(err)
	}

	l.learnsWithoutProblems(knownCatalogues())

	l.wantTitles("Rutto", "Plague", "La peste", "1947")
	l.wantWorkSlug("Rutto", "plague")
}

func TestFinnasRomanisedTitleGivesWayToWikidatasOwnScript(t *testing.T) {
	l := openLibrary(t)
	c := knownCatalogues()
	c.wikidata.broken = wikidata.ErrBusy
	l.imports(read("Rikos ja rangaistus", crimeAudioISBN, "Fyodor Dostoevsky"))
	l.learns(c)
	l.wantTitles("Rikos ja rangaistus", "", "Prestuplenije i nakazanije", "")
	c.wikidata.broken = nil

	l.learnsWithoutProblems(c)

	l.wantTitles("Rikos ja rangaistus", "Crime and Punishment", "Преступленіе и наказаніе", "1866")
	l.wantWorkSlug("Rikos ja rangaistus", "crime-and-punishment")
}

func TestAuthorsSpeltTwoWaysFold(t *testing.T) {
	l := openLibrary(t)
	c := knownCatalogues()
	c.wikidata.works = append(c.wikidata.works, wikidata.Work{ID: "Q208460", AuthorID: "Q991", EnglishTitle: "The Idiot", Titles: []string{"The Idiot", "Idiootti"}})
	l.imports(read("Rikos ja rangaistus", "", "Fedor Dostojevski"), read("The Idiot", "", "Fyodor Dostoevsky"))

	l.learnsWithoutProblems(c)

	if got := l.titles(kind.Author); !slices.Equal(got, []string{"Fyodor Dostoevsky"}) {
		t.Errorf("authors = %v", got)
	}
}

func TestAuthorsApWroteOnBothStayApartAndApIsTold(t *testing.T) {
	l := openLibrary(t)
	c := knownCatalogues()
	c.wikidata.works = append(c.wikidata.works, wikidata.Work{ID: "Q208460", AuthorID: "Q991", EnglishTitle: "The Idiot", Titles: []string{"The Idiot"}})
	l.imports(read("Rikos ja rangaistus", "", "Fedor Dostojevski"), read("The Idiot", "", "Fyodor Dostoevsky"))
	for _, name := range []string{"Fedor Dostojevski", "Fyodor Dostoevsky"} {
		prose := "Long."
		l.change(l.author(name).ID, store.EntryChange{Prose: &prose})
	}

	report := l.learns(c)

	if len(l.items(kind.Author)) != 2 || !problemNaming(report, "Fyodor Dostoevsky", "one person") {
		t.Errorf("authors %v, problems %v", l.titles(kind.Author), report.Problems)
	}
	if report.Counts[books.CountAuthorsMatched] != 1 {
		t.Errorf("counts = %v, want one author matched", report.Counts)
	}
	if again := l.learns(c); again.Counts[books.CountAuthorsMatched] != 0 {
		t.Errorf("counts = %v, want no author matched again", again.Counts)
	}
}

func TestOfSeveralPeopleSharingANameTheOneWithApsTitlesIsTaken(t *testing.T) {
	namesake := wikidata.Person{ID: "Q7", Name: "Albert Camus", Born: "1980"}
	for name, c := range map[string]struct {
		works []wikidata.Work
		born  any
	}{
		"most of ap's titles": {[]wikidata.Work{thePlague, theFall, {ID: "Q70", AuthorID: "Q7", Titles: []string{"Rutto"}}}, "1913"},
		"as many each":        {[]wikidata.Work{thePlague, {ID: "Q70", AuthorID: "Q7", Titles: []string{"Rutto"}}}, nil},
		"none of ap's titles": {[]wikidata.Work{{ID: "Q70", AuthorID: "Q7", Titles: []string{"Accounting"}}}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			l := openLibrary(t)
			from := knownCatalogues()
			from.wikidata.people["Albert Camus"] = []string{"Q7", "Q34670"}
			from.wikidata.details = append(from.wikidata.details, namesake)
			from.wikidata.works = c.works
			l.imports(read("Rutto", "", "Albert Camus"), read("Putoaminen", "", "Albert Camus"))

			l.learnsWithoutProblems(from)

			if got := l.author("Albert Camus").Verdicts.Values["born"]; got != c.born {
				t.Errorf("born = %v, want %v", got, c.born)
			}
			if _, titled := l.book("Rutto").Verdicts.Values[kind.FieldEnglishTitle]; titled != (c.born != nil) {
				t.Errorf("Rutto = %v", l.book("Rutto").Verdicts.Values)
			}
		})
	}
}

func TestAnAuthorApSaidNobodyKnowsIsLeftAlone(t *testing.T) {
	l := openLibrary(t)
	l.imports(read("Rutto", "", "Albert Camus"))
	if err := l.store.AnswerNoMatch(l.ctx, l.author("Albert Camus").ID, record.SourceWikidataAuthor); err != nil {
		t.Fatal(err)
	}
	l.show("Rutto")
	l.learnsWithoutProblems(knownCatalogues())
	if born, known := l.author("Albert Camus").Verdicts.Values["born"]; known {
		t.Errorf("born = %v", born)
	}
	l.wantTitles("Rutto", "", "", "")
	if err := l.store.ChangeOverride(l.ctx, l.workOf(l.book("Rutto")).ID, map[string]any{kind.FieldEnglishTitle: "Plague"}); err != nil {
		t.Fatal(err)
	}
	l.learnsWithoutProblems(knownCatalogues())
	l.wantWorkSlug("Rutto", "rutto")
}

func TestOpenLibraryGivesTheFirstYearWikidataLacks(t *testing.T) {
	for name, c := range map[string]struct {
		row     books.ShelvedBook
		records map[string][]string
		years   map[string]string
		want    string
	}{
		"a book in its own language":                           {read("Walden", "9780141395166", "Henry Thoreau"), nil, map[string]string{"Walden by Henry Thoreau": "1854"}, "1854"},
		"by the original title Finna told":                     {read("Rutto", ruttoOf2009ISBN, "Henry Thoreau"), map[string][]string{ruttoOf2009ISBN: {ruttoOf2009}}, map[string]string{"Rutto by Henry Thoreau": "1948", "La peste by Henry Thoreau": "1947"}, "1947"},
		"never by a finnish heading that may be a translation": {read("Rutto", ruttoISBN, "Henry Thoreau"), nil, map[string]string{"Rutto by Henry Thoreau": "1948"}, ""},
		"never by a heading of a translated book":              {translatedBy("A. Translator", read("Walden", "9780141395166", "Henry Thoreau")), nil, map[string]string{"Walden by Henry Thoreau": "1960"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			l := openLibrary(t)
			from := knownCatalogues()
			from.finna.records = c.records
			from.openLibrary.years = c.years
			l.imports(c.row)

			l.learnsWithoutProblems(from)

			got, _ := l.book(c.row.Title).Verdicts.Values[kind.FieldFirstYear].(string)
			if got != c.want {
				t.Errorf("first year = %q, want %q", got, c.want)
			}
		})
	}
}

func translatedBy(name string, row books.ShelvedBook) books.ShelvedBook {
	row.Translators = []string{name}
	return row
}

func TestACatalogueThatIsDownStopsNoOther(t *testing.T) {
	down := errors.New("status 503")
	setUp := func(t *testing.T) (*library, *catalogues) {
		l := openLibrary(t)
		c := knownCatalogues()
		c.openLibrary.years["Walden by Henry Thoreau"] = "1854"
		l.imports(read("Rutto", ruttoOf2009ISBN, "Albert Camus"), read("Walden", "9780141395166", "Henry Thoreau"))
		return l, c
	}
	yearOfWalden := func(l *library) any { return l.book("Walden").Verdicts.Values[kind.FieldFirstYear] }

	t.Run("finna", func(t *testing.T) {
		l, c := setUp(t)
		c.finna.broken = down
		report := l.learns(c)
		l.wantTitles("Rutto", "The Plague", "La peste", "1947")
		if !problemNaming(report, "Finna", "503") || yearOfWalden(l) != "1854" {
			t.Errorf("problems %v, walden %v", report.Problems, yearOfWalden(l))
		}
	})
	t.Run("wikidata", func(t *testing.T) {
		l, c := setUp(t)
		c.wikidata.broken = wikidata.ErrBusy
		report := l.learns(c)
		l.wantTitles("Rutto", "", "La peste", "")
		if !problemNaming(report, "Wikidata", wikidata.ErrBusy.Error()) || yearOfWalden(l) != "1854" {
			t.Errorf("problems %v, walden %v", report.Problems, yearOfWalden(l))
		}
	})
	t.Run("only author details", func(t *testing.T) {
		l, c := setUp(t)
		c.wikidata.detailsBroken = wikidata.ErrBusy
		report := l.learns(c)
		l.wantTitles("Rutto", "The Plague", "La peste", "1947")
		if !problemNaming(report, "Wikidata", wikidata.ErrBusy.Error()) {
			t.Errorf("problems %v", report.Problems)
		}
		c.wikidata.detailsBroken = nil
		l.learnsWithoutProblems(c)
		if born := l.author("Albert Camus").Verdicts.Values["born"]; born != "1913" {
			t.Errorf("born = %v after the next run", born)
		}
	})
	t.Run("open library", func(t *testing.T) {
		l, c := setUp(t)
		c.openLibrary.broken = down
		report := l.learns(c)
		l.wantTitles("Rutto", "The Plague", "La peste", "1947")
		if !problemNaming(report, "Open Library", "503") {
			t.Errorf("problems %v", report.Problems)
		}
	})
}

func TestADeadCatalogueIsNotAskedForEveryBook(t *testing.T) {
	l := openLibrary(t)
	c := knownCatalogues()
	c.finna.broken = errors.New("status 503")
	c.wikidata.people = nil
	rows := []books.ShelvedBook{}
	for i, isbn := range []string{"9780141185132", "9780141395166", "9789510427484", ruttoISBN, ruttoOf2009ISBN} {
		rows = append(rows, read(fmt.Sprintf("Book %d", i), isbn, "Some One"))
	}
	l.imports(rows...)

	report := l.learns(c)

	if len(c.finna.asked) != 3 || !problemNaming(report, "Finna", "2 books") {
		t.Errorf("asked %d times, problems %v", len(c.finna.asked), report.Problems)
	}
}

func TestFinnaIsAskedPolitely(t *testing.T) {
	l := openLibrary(t)
	c := knownCatalogues()
	l.imports(read("Rutto", ruttoOf2009ISBN, "Albert Camus"), read("Linna", kafkaISBN13, "Franz Kafka"))
	l.learnsWithoutProblems(c)
	if len(c.finna.asked) != 2 || len(c.waits) == 0 || c.waits[0] != 400*time.Millisecond {
		t.Errorf("asked %v, waited %v", c.finna.asked, c.waits)
	}
}

func TestAWriterFinnaNamesSettlesTheCredits(t *testing.T) {
	l := openLibrary(t)
	l.imports(read("Korppi ja kultakuoriainen ja muita kertomuksia", ravenISBN, "Eero Ahmavaara", "Edgar Allan Poe"))

	l.learnsWithoutProblems(knownCatalogues())

	l.wantAuthors("Korppi ja kultakuoriainen ja muita kertomuksia", "Edgar Allan Poe")
	l.wantDecided(l.author("Edgar Allan Poe"), kind.Read, books.RuleAuthorsBooks)
	if got := l.titles(kind.Author); !slices.Equal(got, []string{"Edgar Allan Poe"}) {
		t.Errorf("authors = %v", got)
	}
}

func TestApsCreditsAreNotSettledAgain(t *testing.T) {
	l := openLibrary(t)
	title := "Korppi ja kultakuoriainen ja muita kertomuksia"
	l.imports(read(title, ravenISBN, "Eero Ahmavaara", "Edgar Allan Poe"))
	if err := l.store.SetCredits(l.ctx, l.book(title).ID, reading.BookCredits{Main: "Eero Ahmavaara", SettledBy: reading.SettledByAP}); err != nil {
		t.Fatal(err)
	}
	l.learnsWithoutProblems(knownCatalogues())
	l.wantAuthors(title, "Eero Ahmavaara")
}

func TestTwoWorksWithOneTitleGetDifferentSlugs(t *testing.T) {
	l := openLibrary(t)
	c := knownCatalogues()
	l.imports(read("Kertomukset", "", "A. Author"), read("Kertomukset", "", "B. Author"))
	l.learnsWithoutProblems(c)
	slugs := []string{}
	for _, work := range l.items(kind.Work) {
		slugs = append(slugs, work.Slug)
	}
	if !slices.Equal(slugs, []string{"kertomukset", "kertomukset-2"}) {
		t.Errorf("slugs = %v", slugs)
	}
}

func TestAWorkThatHasBeenPublicKeepsItsSlug(t *testing.T) {
	for name, publish := range map[string]func(l *library){
		"public now":         func(l *library) { l.show("Rikos ja rangaistus") },
		"public for a while": func(l *library) { l.show("Rikos ja rangaistus"); l.hide("Rikos ja rangaistus") },
	} {
		t.Run(name, func(t *testing.T) {
			l := openLibrary(t)
			l.imports(read("Rikos ja rangaistus", crimeAudioISBN, "Fyodor Dostoevsky"))
			l.learnsWithoutProblems(strangersToWikidata())
			publish(l)
			l.learnsWithoutProblems(knownCatalogues())
			l.wantTitles("Rikos ja rangaistus", "Crime and Punishment", "Преступленіе и наказаніе", "1866")
			l.wantWorkSlug("Rikos ja rangaistus", "rikos-ja-rangaistus")
		})
	}
}

func TestAWorkWhosePublicVersionWasDismissedKeepsItsSlug(t *testing.T) {
	l := openLibrary(t)
	l.imports(read("Rikos ja rangaistus", crimeAudioISBN, "Fyodor Dostoevsky"))
	l.learnsWithoutProblems(strangersToWikidata())
	l.show("Rikos ja rangaistus")
	work := l.workOf(l.book("Rikos ja rangaistus")).ID
	l.dismiss(l.book("Rikos ja rangaistus").ID)
	if err := l.store.ChangeOverride(l.ctx, work, map[string]any{kind.FieldEnglishTitle: "Crime and Punishment"}); err != nil {
		t.Fatal(err)
	}

	l.learnsWithoutProblems(knownCatalogues())

	if got := l.view(work).Slug; got != "rikos-ja-rangaistus" {
		t.Errorf("the work is at %q", got)
	}
}

func TestAPublicSlugWinsWhenWorksFold(t *testing.T) {
	for _, public := range []string{"The Plague", "Rutto"} {
		t.Run(public, func(t *testing.T) {
			l := openLibrary(t)
			l.imports(plagueRow, read("Rutto", "", "Albert Camus"))
			l.hide("The Plague")
			l.hide("Rutto")
			l.learnsWithoutProblems(strangersToWikidata())
			l.show(public)
			l.learnsWithoutProblems(knownCatalogues())
			l.wantWorkSlug("Rutto", store.Slugify(public))
		})
	}
}

func TestWhenTwoPublicWorksFoldApHearsWhichAddressIsGone(t *testing.T) {
	l := openLibrary(t)
	l.imports(plagueRow, read("Rutto", "", "Albert Camus"))
	l.learnsWithoutProblems(strangersToWikidata())
	l.show("The Plague")
	l.show("Rutto")
	report := l.learns(knownCatalogues())
	l.wantWorkSlug("Rutto", "the-plague")
	if !problemNaming(report, "/log/book/rutto", "/log/book/the-plague") {
		t.Errorf("problems = %v", report.Problems)
	}
}

func TestADismissedBookAsksNothing(t *testing.T) {
	l := openLibrary(t)
	c := knownCatalogues()
	l.imports(read("Rutto", ruttoOf2009ISBN, "Albert Camus"))
	l.dismiss(l.book("Rutto").ID)
	l.learnsWithoutProblems(c)
	if len(c.finna.asked)+len(c.wikidata.asked)+len(c.openLibrary.asked) != 0 {
		t.Errorf("asked %v, %v, %v", c.finna.asked, c.wikidata.asked, c.openLibrary.asked)
	}
}

func TestAnISBNThatLosesItsOriginalTitleLosesWhatCameFromIt(t *testing.T) {
	for name, c := range map[string]struct {
		records []string
		broken  error
	}{
		"the new record has none": {[]string{strings.ReplaceAll(ruttoOf2009, `"La peste"`, ``)}, nil},
		"no record":               {nil, nil},
		"finna is down":           {nil, errors.New("status 503")},
	} {
		t.Run(name, func(t *testing.T) {
			l := openLibrary(t)
			from := strangersToWikidata()
			from.openLibrary.years["La peste by Albert Camus"] = "1947"
			l.imports(read("Rutto", ruttoOf2009ISBN, "Albert Camus"))
			l.learnsWithoutProblems(from)
			l.wantTitles("Rutto", "", "La peste", "1947")
			from.finna.records[ruttoISBN] = nil
			for _, record := range c.records {
				from.finna.records[ruttoISBN] = append(from.finna.records[ruttoISBN], strings.ReplaceAll(record, "978-951-1-24219-2", ruttoISBN))
			}
			from.finna.broken = c.broken
			l.imports(read("Rutto", ruttoISBN, "Albert Camus"))

			l.learns(from)

			l.wantTitles("Rutto", "", "", "")
		})
	}
}

func TestAnotherVersionKeepsTheOriginalTitleOfTheWork(t *testing.T) {
	l := openLibrary(t)
	c := knownCatalogues()
	l.imports(plagueRow, read("Rutto", ruttoOf2009ISBN, "Albert Camus"))
	l.learnsWithoutProblems(c)
	l.imports(withISBN(plagueRow, "9780141395166"), read("Rutto", ruttoOf2009ISBN, "Albert Camus"))
	l.learnsWithoutProblems(c)
	if claims, err := l.store.RecordedClaims(l.ctx, record.SourceFinnaTitle); err != nil || len(claims) != 1 {
		t.Errorf("original titles = %v (%v)", claims, err)
	}
}

func TestApsTitleThatGivesWayInAFoldIsTold(t *testing.T) {
	l := openLibrary(t)
	l.imports(plagueRow, read("Rutto", "", "Albert Camus"))
	for title, english := range map[string]string{"The Plague": "Plague", "Rutto": "Pest"} {
		if err := l.store.ChangeOverride(l.ctx, l.workOf(l.book(title)).ID, map[string]any{kind.FieldEnglishTitle: english, kind.FieldFirstYear: "1947"}); err != nil {
			t.Fatal(err)
		}
	}

	report := l.learns(knownCatalogues())

	kept, _ := l.book("Rutto").Verdicts.Values[kind.FieldEnglishTitle].(string)
	loser := map[string][]string{"Plague": {"Rutto", "Pest"}, "Pest": {"The Plague", "Plague"}}[kept]
	if len(loser) == 0 || len(report.Problems) != 1 || !strings.HasPrefix(report.Problems[0], loser[0]+": ") || !problemNaming(report, loser[1], "gave way to "+kept) {
		t.Errorf("kept %q, problems = %v", kept, report.Problems)
	}
}

func TestAnEditionApChoseSinceTheRowWasHeldKeepsItHeld(t *testing.T) {
	for name, c := range map[string]struct {
		day  string
		held int
	}{
		"before the held day": {"2026-12-04", 0},
		"on the held day":     {"2026-12-05", 1},
		"after the held day":  {"2026-12-06", 1},
	} {
		t.Run(name, func(t *testing.T) {
			l := openLibrary(t)
			l.imports(plagueRow)
			l.day = "2026-12-05"
			l.imports(read("Rutto", ruttoOf2009ISBN, "Albert Camus"))
			plague := l.book("The Plague").ID
			chosen := reading.BookEdition{Title: "The Plague", ISBN: camusISBN, Publisher: "Penguin", ChosenOn: reading.EditionTyped}
			l.chooseEdition(plague, chosen)
			if _, err := l.d.Exec(`UPDATE record_claim SET changed_at = ? WHERE source = ?`, c.day+"T10:00:00Z", record.SourceBookEdition); err != nil {
				t.Fatal(err)
			}

			l.learns(knownCatalogues())

			if len(l.heldRows()) != c.held {
				t.Errorf("held = %+v", l.heldRows())
			}
			if c.held == 1 && fmt.Sprint(l.edition(plague)) != fmt.Sprint(chosen) {
				t.Errorf("edition = %+v", l.edition(plague))
			}
		})
	}
}

func TestAPublicBookGetsItsEnglishAddressOnTheFirstLookupAndKeepsIt(t *testing.T) {
	for name, wikidataDownFirst := range map[string]error{"wikidata answers": nil, "wikidata is down first": wikidata.ErrBusy} {
		t.Run(name, func(t *testing.T) {
			l := openLibrary(t)
			c := knownCatalogues()
			l.imports(read("Rikos ja rangaistus", crimeAudioISBN, "Fyodor Dostoevsky"))
			l.show("Rikos ja rangaistus")
			if wikidataDownFirst != nil {
				c.wikidata.broken = wikidataDownFirst
				l.learns(c)
				l.wantWorkSlug("Rikos ja rangaistus", "rikos-ja-rangaistus")
				c.wikidata.broken = nil
			}
			l.learnsWithoutProblems(c)
			l.wantWorkSlug("Rikos ja rangaistus", "crime-and-punishment")

			if err := l.store.ChangeOverride(l.ctx, l.workOf(l.book("Rikos ja rangaistus")).ID, map[string]any{kind.FieldEnglishTitle: "The Crime"}); err != nil {
				t.Fatal(err)
			}
			l.learnsWithoutProblems(c)
			l.wantWorkSlug("Rikos ja rangaistus", "crime-and-punishment")
		})
	}
}

func TestABookWhoseAuthorsAreUnclearHasNotBeenLookedUp(t *testing.T) {
	l := openLibrary(t)
	c := knownCatalogues()
	l.imports(read("Rutto", "", "Albert Camus", "Juha Mannerkorpi"))
	l.show("Rutto")
	l.learnsWithoutProblems(c)
	if err := l.store.SetCredits(l.ctx, l.book("Rutto").ID, reading.BookCredits{Main: "Albert Camus", SettledBy: reading.SettledByAP}); err != nil {
		t.Fatal(err)
	}
	l.learnsWithoutProblems(c)
	l.wantWorkSlug("Rutto", "the-plague")
}

func TestASeparatePublicWorkKeepsItsAddress(t *testing.T) {
	l := openLibrary(t)
	c := knownCatalogues()
	l.imports(read("Rutto", "", "Albert Camus"))
	l.show("Rutto")
	l.separate("Rutto")
	l.learnsWithoutProblems(c)
	if err := l.store.ChangeOverride(l.ctx, l.workOf(l.book("Rutto")).ID, map[string]any{kind.FieldEnglishTitle: "Plague"}); err != nil {
		t.Fatal(err)
	}
	l.learnsWithoutProblems(c)
	l.wantWorkSlug("Rutto", "rutto")
}

func TestABookAddedWhileWikidataAnswersHasNotBeenLookedUp(t *testing.T) {
	l := openLibrary(t)
	c := knownCatalogues()
	l.imports(read("Rutto", "", "Albert Camus"))
	c.wikidata.during = func() {
		c.wikidata.during = nil
		l.imports(read("Rutto", "", "Albert Camus"), read("Muistelmat", "", "Uusi Kirjailija"))
	}

	l.learnsWithoutProblems(c)

	awaiting, err := l.store.WorksAwaitingTitles(l.ctx)
	if err != nil || len(awaiting) != 1 || awaiting[0] != l.workOf(l.book("Muistelmat")).ID {
		t.Errorf("awaiting = %v (%v)", awaiting, err)
	}
}

func TestARecordUnderAnotherTitleNeedsTheBooksWriterFirst(t *testing.T) {
	l := openLibrary(t)
	c := strangersToWikidata()
	c.finna.records[ruttoOf2009ISBN] = []string{`{"title":"Kuoleman nimi","publishers":["Otava"],"isbns":["978-951-1-24219-2"],
		"nonPresenterAuthors":[{"name":"Fearing, Kenneth"},{"name":"Camus, Albert"}]}`}
	l.imports(read("Rutto", ruttoISBN, "Albert Camus"))
	l.imports(read("Rutto", ruttoOf2009ISBN, "Albert Camus"))

	l.learnsWithoutProblems(c)

	if publisher, shown := l.book("Rutto").Verdicts.Values["publisher"]; shown {
		t.Errorf("publisher = %v", publisher)
	}
}
