package books

import (
	"slices"
	"strings"

	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/wikidata"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

type titles struct {
	heading  string
	original string
}

func (l *library) titlesOf(book store.KnownBook) titles {
	work, _ := matchable(l.works, book.WorkID)
	return titles{heading: book.Title, original: shownText(work, kind.FieldOriginalTitle)}
}

func (t titles) fitAnyOf(works []wikidata.Work) bool {
	return len(titled(t.heading, works)) > 0 || len(titled(t.original, works)) > 0
}

var sortsOfBook = []string{"kuunnelma", "romaani", "näytelmä", "novel", "a novel"}

func withoutTheSortOfBook(title string) string {
	at := strings.LastIndex(title, ":")
	if at < 0 || !slices.Contains(sortsOfBook, strings.ToLower(strings.TrimSpace(title[at+1:]))) {
		return title
	}
	return title[:at]
}

func titled(title string, works []wikidata.Work) []wikidata.Work {
	wanted := reading.Normalized(withoutTheSortOfBook(title))
	if wanted == "" {
		return nil
	}
	fitting := []wikidata.Work{}
	for _, work := range works {
		isTitledSo := slices.ContainsFunc(work.Titles, func(known string) bool { return reading.Normalized(known) == wanted })
		isListed := slices.ContainsFunc(fitting, func(other wikidata.Work) bool { return other.ID == work.ID })
		if isTitledSo && !isListed {
			fitting = append(fitting, work)
		}
	}
	return fitting
}

func (l *library) openWorks() []store.Matchable {
	return slices.DeleteFunc(slices.Clone(l.works), func(work store.Matchable) bool {
		return work.Standing != store.MatchOpen || len(l.versionsOf(work.ItemID)) == 0
	})
}

func (l *library) worksByTheWriterOf(book store.KnownBook, answers *wikidataAnswers) []wikidata.Work {
	author, known := matchable(l.authors, l.writerOf[book.ItemID])
	if !known {
		return nil
	}
	person, found := l.personOf(author, answers)
	if !found {
		return nil
	}
	return answers.works[person]
}

func (l *library) workOnWikidata(work store.Matchable, answers *wikidataAnswers) (wikidata.Work, bool) {
	byHeading, byOriginal := []wikidata.Work{}, []wikidata.Work{}
	for _, version := range l.versionsOf(work.ItemID) {
		written := l.worksByTheWriterOf(version, answers)
		fitting := titled(version.Title, written)
		best, isClear := theBestKnown(fitting)
		if len(fitting) > 0 && !isClear {
			return wikidata.Work{}, false
		}
		if isClear {
			byHeading = append(byHeading, best)
		}
		byOriginal = append(byOriginal, titled(l.titlesOf(version).original, written)...)
	}
	if len(byHeading) > 0 {
		return theOnlyOne(byHeading)
	}
	return theOnlyOne(byOriginal)
}

func theBestKnown(works []wikidata.Work) (wikidata.Work, bool) {
	sitelinks := map[string]int{}
	for _, work := range works {
		sitelinks[work.ID] = work.Sitelinks
	}
	best, isClear := theOnlyBest(sitelinks)
	at := slices.IndexFunc(works, func(work wikidata.Work) bool { return work.ID == best })
	if !isClear || at < 0 {
		return wikidata.Work{}, false
	}
	return works[at], true
}

func theOnlyOne(works []wikidata.Work) (wikidata.Work, bool) {
	if len(works) == 0 || slices.ContainsFunc(works, func(work wikidata.Work) bool { return work.ID != works[0].ID }) {
		return wikidata.Work{}, false
	}
	return works[0], true
}
