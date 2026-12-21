package books_test

import (
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/books"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/take"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

func kafkas(title string, shelf reading.Shelf, added string) books.ShelvedBook {
	return on(shelf, addedOn(shelved(title, "Franz Kafka"), added))
}

func TestAnAuthorFollowsTheirBooks(t *testing.T) {
	want, read := kafkas("Amerikka", reading.ShelfWant, "2024-09-09"), kafkas("Linna", reading.ShelfRead, "2024-02-02")
	dropped := kafkas("Kertomukset", reading.ShelfDropped, "2024-03-03")
	current := kafkas("Oikeusjuttu", reading.ShelfReading, "2024-01-01")
	blank := kafkas("Kirjeet", reading.ShelfNone, "2024-10-10")
	for _, c := range []struct {
		name   string
		rows   []books.ShelvedBook
		status string
		by     string
		since  string
	}{
		{"one being read leads", []books.ShelvedBook{want, read, dropped, current, blank}, kind.Reading, books.RuleAuthorsBooks, "2024-01-01"},
		{"one read beats a wanted one", []books.ShelvedBook{want, read, blank}, kind.Read, books.RuleAuthorsBooks, "2024-02-02"},
		{"one dropped counts as read", []books.ShelvedBook{want, dropped}, kind.Read, books.RuleAuthorsBooks, "2024-03-03"},
		{"read and dropped date by the newest", []books.ShelvedBook{dropped, read}, kind.Read, books.RuleAuthorsBooks, "2024-03-03"},
		{"only wanted", []books.ShelvedBook{want, blank}, kind.Want, books.RuleAuthorsBooks, "2024-09-09"},
		{"only untriaged", []books.ShelvedBook{blank}, kind.Untriaged, take.Nobody, undated},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := openLibrary(t)
			l.imports(c.rows...)
			l.wantStatus(l.author("Franz Kafka"), c.status, c.by, c.since)
		})
	}
}

func TestAnAuthorFollowsApsWordOnABookAndIgnoresDismissedOnes(t *testing.T) {
	l := openLibrary(t)
	l.imports(kafkas("Linna", reading.ShelfWant, addedInMay), kafkas("Amerikka", reading.ShelfReading, addedInJune))
	l.chooseStatus(l.book("Linna").ID, kind.Read)
	amerikka := l.book("Amerikka").ID
	l.dismiss(amerikka)
	l.wantDecided(l.author("Franz Kafka"), kind.Read, books.RuleAuthorsBooks)

	restored := store.Kept
	l.change(amerikka, store.EntryChange{Dismissal: &restored})
	l.wantDecided(l.author("Franz Kafka"), kind.Reading, books.RuleAuthorsBooks)
}

func TestACoAuthorFollowsTheBookToo(t *testing.T) {
	l := openLibrary(t)
	l.imports(ravenRow)
	l.nameAuthor(l.book("Korppi ja kultakuoriainen").ID, reading.BookCredits{Main: "Edgar Allan Poe", With: []string{"Eero Ahmavaara"}, SettledBy: reading.SettledByAP})
	l.imports(ravenRow)
	l.wantStatus(l.author("Eero Ahmavaara"), kind.Read, books.RuleAuthorsBooks, addedInMay)
}

func TestApsAuthorStatusCompetesByNewestWord(t *testing.T) {
	l := openLibrary(t)
	l.imports(castleRow)
	kafka := l.author("Franz Kafka").ID
	l.chooseStatus(kafka, kind.Read)

	l.day = tomorrow()
	l.imports(castleRow)
	l.wantDecided(l.view(kafka), kind.Read, record.SourceAP)

	l.imports(on(reading.ShelfReading, castleRow))
	l.wantStatus(l.view(kafka), kind.Reading, books.RuleAuthorsBooks, l.day)
}

func TestADismissedAuthorStaysDismissed(t *testing.T) {
	l := openLibrary(t)
	l.imports(castleRow)
	kafka := l.author("Franz Kafka").ID
	l.dismiss(kafka)

	l.day = tomorrow()
	l.imports(on(reading.ShelfReading, castleRow), kafkas("Amerikka", reading.ShelfRead, addedInJune))
	if view := l.view(kafka); view.DismissedAt == "" || len(l.items(kind.Author)) != 1 {
		t.Errorf("a dismissed author came back: %+v", view)
	}
}

func TestADismissedAuthorWithoutAnEntryIsNotLogged(t *testing.T) {
	l := openLibrary(t)
	l.imports(castleRow)
	kafka := l.author("Franz Kafka").ID
	l.dismiss(kafka)
	if _, err := l.d.Exec(`DELETE FROM entry WHERE item_id = ?`, kafka); err != nil {
		t.Fatal(err)
	}
	l.imports(castleRow)
	if entries := l.table(`SELECT * FROM entry WHERE item_id = ?`, kafka); len(entries) != 0 {
		t.Errorf("a dismissed author was logged: %v", entries)
	}
}

func TestNoRuleProposesAnythingForAWork(t *testing.T) {
	l := openLibrary(t)
	l.imports(plagueRow, castleRow, ravenRow)
	misplaced := record.Identity{Source: record.SourceStoryGraphTake, ExternalID: record.SourceBookWork + ":w1"}
	if err := l.store.PutClaim(l.ctx, record.Identity{Source: record.SourceBookWork, ExternalID: "w1"}, reading.BookWork{Title: "Work"}); err != nil {
		t.Fatal(err)
	}
	if err := l.store.PutClaim(l.ctx, misplaced, reading.BookSiteTake{Shelf: reading.ShelfRead}); err != nil {
		t.Fatal(err)
	}
	if err := l.store.ProposeAll(l.ctx); err != nil {
		t.Fatalf("a take on a work stopped the rules: %v", err)
	}
	for _, table := range []string{"entry", "proposal"} {
		if got := l.table(`SELECT t.* FROM `+table+` t JOIN item i ON i.id = t.item_id WHERE i.kind = ?`, kind.Work); len(got) != 0 {
			t.Errorf("%s rows of works = %v", table, got)
		}
	}
}
