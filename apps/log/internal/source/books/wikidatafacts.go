package books

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/wikidata"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
)

type wikidataAnswers struct {
	namesAsked  []string
	peopleAsked []string
	people      map[string][]string
	works       map[string][]wikidata.Work
	details     map[string]wikidata.Person
}

func (r *factsRun) learnFromWikidata(ctx context.Context) error {
	answers, err := r.askWikidata(ctx)
	if err != nil || answers == nil {
		return err
	}
	if err := r.matchAuthorsAndWorks(ctx, answers); err != nil {
		return err
	}
	if err := r.closeTheLookup(ctx, answers); err != nil {
		return err
	}
	settled, err := r.settleHeldSwaps(ctx, answers)
	if err != nil || settled == 0 {
		return err
	}
	return r.learnFromFinna(ctx)
}

func (r *factsRun) askWikidata(ctx context.Context) (*wikidataAnswers, error) {
	lib, err := r.library(ctx)
	if err != nil {
		return nil, err
	}
	held, err := r.heldSwaps(ctx, lib)
	if err != nil {
		return nil, err
	}
	answers := &wikidataAnswers{people: map[string][]string{}, works: map[string][]wikidata.Work{}}
	if answers.namesAsked = lib.namesToAsk(); len(answers.namesAsked) > 0 {
		if answers.people, err = r.Wikidata.Authors(ctx, answers.namesAsked); err != nil {
			return nil, r.wikidataFailed(ctx, err)
		}
	}
	answers.peopleAsked = lib.peopleToAsk(answers, held)
	if len(answers.peopleAsked) == 0 {
		return answers, nil
	}
	works, err := r.Wikidata.WorksOf(ctx, answers.peopleAsked)
	if err != nil {
		return nil, r.wikidataFailed(ctx, err)
	}
	for _, work := range works {
		answers.works[work.AuthorID] = append(answers.works[work.AuthorID], work)
	}
	newlyKnown := []string{}
	for _, author := range lib.openAuthors() {
		if person, found := lib.personOf(author, answers); found {
			newlyKnown = append(newlyKnown, person)
		}
	}
	if len(newlyKnown) > 0 {
		if answers.details, err = r.Wikidata.AuthorDetails(ctx, distinct(newlyKnown)); err != nil {
			answers.details = nil
			return answers, r.wikidataFailed(ctx, err)
		}
	}
	return answers, nil
}

func (r *factsRun) wikidataFailed(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	r.progress.Problem("Wikidata had no answer: %v", err)
	return nil
}

func distinct(values []string) []string {
	return slices.Compact(slices.Sorted(slices.Values(values)))
}

func (l *library) openAuthors() []store.Matchable {
	return slices.DeleteFunc(slices.Clone(l.authors), func(author store.Matchable) bool {
		return author.Standing != store.MatchOpen || len(l.creditedOn[author.ItemID]) == 0
	})
}

func (l *library) namesToAsk() []string {
	names := []string{}
	for _, author := range l.openAuthors() {
		names = append(names, namesOf(author, l.namesAsWritten)...)
	}
	return distinct(names)
}

func namesOf(author store.Matchable, asWritten map[string]reading.AuthorName) []string {
	names := []string{}
	for _, id := range author.Identities {
		if name, known := asWritten[id.ExternalID]; known && id.Source == record.SourceAuthorName {
			names = append(names, name.Name)
		}
	}
	return names
}

func (l *library) peopleToAsk(answers *wikidataAnswers, held []heldSwap) []string {
	people := []string{}
	for _, author := range l.openAuthors() {
		people = append(people, l.candidatesFor(author, answers)...)
	}
	for _, work := range l.openWorks() {
		for _, version := range l.versionsOf(work.ItemID) {
			if author, known := matchable(l.authors, l.writerOf[version.ItemID]); known && author.Standing == store.MatchMade {
				people = append(people, author.MatchedTo)
			}
		}
	}
	for _, swap := range held {
		if author, known := matchable(l.authors, l.writerOf[swap.candidate.ItemID]); known && author.Standing == store.MatchMade {
			people = append(people, author.MatchedTo)
		}
	}
	return distinct(people)
}

func (l *library) candidatesFor(author store.Matchable, answers *wikidataAnswers) []string {
	candidates := []string{}
	for _, name := range namesOf(author, l.namesAsWritten) {
		candidates = append(candidates, answers.people[name]...)
	}
	return distinct(candidates)
}

func (l *library) personOf(author store.Matchable, answers *wikidataAnswers) (string, bool) {
	switch author.Standing {
	case store.MatchMade:
		return author.MatchedTo, true
	case store.MatchRefused:
		return "", false
	}
	matches := map[string]int{}
	for _, candidate := range l.candidatesFor(author, answers) {
		works := map[int64]struct{}{}
		for _, bookID := range l.creditedOn[author.ItemID] {
			book, _ := l.book(bookID)
			if l.titlesOf(book).fitAnyOf(answers.works[candidate]) {
				works[book.WorkID] = struct{}{}
			}
		}
		if len(works) > 0 {
			matches[candidate] = len(works)
		}
	}
	return theOnlyBest(matches)
}

func theOnlyBest(scores map[string]int) (string, bool) {
	if len(scores) == 0 {
		return "", false
	}
	highest := slices.Max(slices.Collect(maps.Values(scores)))
	best := []string{}
	for id, score := range scores {
		if score == highest {
			best = append(best, id)
		}
	}
	return best[0], len(best) == 1
}

func (r *factsRun) matchAuthorsAndWorks(ctx context.Context, answers *wikidataAnswers) error {
	release := r.Store.HoldBooks()
	defer release()
	lib, err := r.library(ctx)
	if err != nil {
		return err
	}
	matchedTo := map[int64]wikidata.Work{}
	for _, work := range lib.openWorks() {
		if found, matches := lib.workOnWikidata(work, answers); matches {
			matchedTo[work.ItemID] = found
		}
	}
	for _, author := range lib.openAuthors() {
		person, found := lib.personOf(author, answers)
		if details, known := answers.details[person]; found && known {
			r.matchAuthor(ctx, author, details)
		}
	}
	for _, workID := range slices.Sorted(maps.Keys(matchedTo)) {
		r.matchWork(ctx, workID, lib.versionsOf(workID)[0].Title, matchedTo[workID])
	}
	return nil
}

func (r *factsRun) closeTheLookup(ctx context.Context, answers *wikidataAnswers) error {
	release := r.Store.HoldBooks()
	defer release()
	lib, err := r.library(ctx)
	if err != nil {
		return err
	}
	r.settleOriginalTitles(ctx, lib)
	awaiting, err := r.Store.WorksAwaitingTitles(ctx)
	if err != nil {
		return err
	}
	lookedUp := slices.DeleteFunc(awaiting, func(workID int64) bool { return !lib.isLookedUp(workID, answers) })
	if len(lookedUp) == 0 {
		return nil
	}
	return r.Store.WriteBooks(ctx, func(w *store.BookWriter) error { return w.TitlesLookedUp(ctx, lookedUp) })
}

func (l *library) isLookedUp(workID int64, answers *wikidataAnswers) bool {
	work, known := matchable(l.works, workID)
	if !known {
		return false
	}
	return work.Standing != store.MatchOpen || slices.ContainsFunc(l.versionsOf(workID), func(version store.KnownBook) bool {
		writer, known := matchable(l.authors, l.writerOf[version.ItemID])
		return known && l.isAnswered(writer, answers)
	})
}

func (l *library) isAnswered(writer store.Matchable, answers *wikidataAnswers) bool {
	if writer.Standing != store.MatchOpen {
		return true
	}
	return !slices.ContainsFunc(namesOf(writer, l.namesAsWritten), func(name string) bool { return !slices.Contains(answers.namesAsked, name) })
}

func (r *factsRun) matchAuthor(ctx context.Context, author store.Matchable, person wikidata.Person) {
	id := record.Identity{Source: record.SourceWikidataAuthor, ExternalID: person.ID}
	result := r.match(ctx, author.ItemID, person.Name, CountAuthorsMatched, id, reading.WikidataAuthor{
		Name: person.Name, Born: person.Born, Died: person.Died, Country: person.Country,
	})
	r.tellWhatGaveWay(result.GaveWay, "the two authors are one person")
	if result.Outcome == store.MatchedButKeptApart {
		r.progress.Problem("%s: two authors are one person to Wikidata, but both have something written by ap, so they stay apart", person.Name)
	}
}

func (r *factsRun) tellWhatGaveWay(words []store.GivenWay, because string) {
	for _, line := range whatGaveWay(words, because) {
		r.progress.Problem("%s", line)
	}
}

const becauseOneWork = "the two books are one work"

func whatGaveWay(words []store.GivenWay, because string) []string {
	lines := []string{}
	for _, word := range words {
		lines = append(lines, fmt.Sprintf("%s: its %s %s, chosen in the log, gave way to %s, since %s", word.Title, strings.ReplaceAll(word.Field, "_", " "), spoken(word.Value), spoken(word.To), because))
	}
	return lines
}

func addressGone(title, gone, kept string) string {
	return fmt.Sprintf("%s: /log/book/%s is gone, since it is the same work as /log/book/%s", title, gone, kept)
}

func spoken(value any) string {
	switch shown := value.(type) {
	case nil:
		return "nothing"
	case []string:
		if len(shown) == 0 {
			return "nothing"
		}
		return strings.Join(shown, ", ")
	}
	return fmt.Sprint(value)
}

func (r *factsRun) matchWork(ctx context.Context, workID int64, title string, found wikidata.Work) {
	id := record.Identity{Source: record.SourceWikidata, ExternalID: found.ID}
	result := r.match(ctx, workID, title, CountWorksMatched, id, reading.WikidataWork{
		EnglishTitle: found.EnglishTitle, OriginalTitle: found.OriginalTitle, FirstYear: found.FirstYear,
	})
	r.tellWhatGaveWay(result.GaveWay, becauseOneWork)
	if result.GoneAddress != "" {
		r.progress.Problem("%s", addressGone(title, result.GoneAddress, result.Address))
	}
}

func (r *factsRun) match(ctx context.Context, itemID int64, title, count string, id record.Identity, data any) store.MatchResult {
	result := store.MatchResult{Outcome: store.MatchNotOpen}
	creditsGone := []string{}
	err := r.Store.WriteBooks(ctx, func(w *store.BookWriter) error {
		matched, err := w.MatchWhileOpen(ctx, itemID, id, data)
		if err == nil && matched.Outcome == store.MatchedAndJoined && id.Source == record.SourceWikidata {
			creditsGone, err = agreeOnCredits(ctx, w, matched.ItemID)
		}
		if err == nil {
			result = matched
		}
		return err
	})
	if err != nil {
		r.progress.Problem("%s: matching it to %s: %v", title, id, err)
		return store.MatchResult{Outcome: store.MatchNotOpen}
	}
	for _, problem := range creditsGone {
		r.progress.Problem("%s", problem)
	}
	if result.Outcome == store.MatchedAlone || result.Outcome == store.MatchedAndJoined {
		r.progress.Add(count, 1)
		r.progress.ChangedData()
	}
	return result
}
