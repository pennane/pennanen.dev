package books

import (
	"cmp"
	"slices"

	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
)

type Outcome string

const (
	Same      Outcome = "same"
	New       Outcome = "new"
	Swapped   Outcome = "swapped"
	Ambiguous Outcome = "ambiguous"
)

type Recognised struct {
	Outcome    Outcome
	ItemID     int64
	Candidates []int64
}

type fits func(ShelvedBook, store.KnownBook) bool

var waysToBeTheSameBestFirst = []fits{
	hasTheISBNOfItsRow,
	hasTheISBNApChose,
	hasTheTitleOfItsRow,
	hasTheTitleShownOfABookWithARow,
	hasTheTitleShown,
}

func Recognise(rows []ShelvedBook, known []store.KnownBook) []Recognised {
	r := recognition{
		rows:     rows,
		known:    slices.SortedFunc(slices.Values(known), func(a, b store.KnownBook) int { return cmp.Compare(a.ItemID, b.ItemID) }),
		found:    make([]Recognised, len(rows)),
		standing: map[int64]standing{},
	}
	for _, isTheSame := range waysToBeTheSameBestFirst {
		r.judge(r.unsettled(), isTheSame, sameAs)
	}
	r.judge(r.missing(), couldBeASwapOf, probablySwappedFrom)
	for _, row := range r.openRows() {
		r.found[row] = Recognised{Outcome: New}
	}
	return r.found
}

type standing string

const (
	unclaimed standing = ""
	settled   standing = "settled"
	contested standing = "contested"
)

type recognition struct {
	rows     []ShelvedBook
	known    []store.KnownBook
	found    []Recognised
	standing map[int64]standing
}

func sameAs(itemID int64) Recognised {
	return Recognised{Outcome: Same, ItemID: itemID}
}

func probablySwappedFrom(itemID int64) Recognised {
	return Recognised{Outcome: Swapped, Candidates: []int64{itemID}}
}

func (r *recognition) judge(candidates []store.KnownBook, matches fits, theOnlyMatch func(itemID int64) Recognised) {
	fitting := map[int][]int64{}
	claims := map[int64]int{}
	for _, row := range r.openRows() {
		for _, book := range candidates {
			if matches(r.rows[row], book) {
				fitting[row] = append(fitting[row], book.ItemID)
				claims[book.ItemID]++
			}
		}
	}
	for row, itemIDs := range fitting {
		if len(itemIDs) == 1 && claims[itemIDs[0]] == 1 && r.standing[itemIDs[0]] == unclaimed {
			r.found[row] = theOnlyMatch(itemIDs[0])
			r.standing[itemIDs[0]] = settled
			continue
		}
		r.found[row] = Recognised{Outcome: Ambiguous, Candidates: itemIDs}
		for _, itemID := range itemIDs {
			r.standing[itemID] = contested
		}
	}
}

func (r *recognition) openRows() []int {
	open := []int{}
	for row, found := range r.found {
		if found.Outcome == "" {
			open = append(open, row)
		}
	}
	return open
}

func (r *recognition) unsettled() []store.KnownBook {
	return r.booksWhere(func(book store.KnownBook) bool { return r.standing[book.ItemID] != settled })
}

func (r *recognition) missing() []store.KnownBook {
	return r.booksWhere(func(book store.KnownBook) bool {
		return len(book.Rows) > 0 && r.standing[book.ItemID] == unclaimed
	})
}

func (r *recognition) booksWhere(kept func(store.KnownBook) bool) []store.KnownBook {
	return slices.DeleteFunc(slices.Clone(r.known), func(book store.KnownBook) bool { return !kept(book) })
}

func hasTheISBNOfItsRow(row ShelvedBook, book store.KnownBook) bool {
	return isTheSameISBN(row.ISBN, book.RowISBN)
}

func hasTheISBNApChose(row ShelvedBook, book store.KnownBook) bool {
	return isTheSameISBN(row.ISBN, book.ISBN)
}

func hasTheTitleOfItsRow(row ShelvedBook, book store.KnownBook) bool {
	return book.Format != reading.FormatTheatre &&
		canBeOneFormat(row.Format, book.RowFormat) &&
		isTheSameText(row.Title, book.RowTitle) &&
		(shareAnAuthor(row.Authors, book.Authors) || nobodyIsNamed(row.Authors, book.Authors))
}

func hasTheTitleShownOfABookWithARow(row ShelvedBook, book store.KnownBook) bool {
	return len(book.Rows) > 0 && hasTheTitleShown(row, book)
}

func hasTheTitleShown(row ShelvedBook, book store.KnownBook) bool {
	return canBeOneFormat(row.Format, book.Format) &&
		isTheSameText(row.Title, book.Title) &&
		shareAnAuthor(row.Authors, book.Authors)
}

func couldBeASwapOf(row ShelvedBook, book store.KnownBook) bool {
	return row.DateAdded != "" && row.DateAdded == book.DateAdded && shareAnAuthor(row.Authors, book.Authors)
}

func isTheSameISBN(a, b string) bool {
	isbn := reading.ISBN13(a)
	return isbn != "" && isbn == reading.ISBN13(b)
}

func isTheSameText(a, b string) bool {
	normalized := reading.Normalized(a)
	return normalized != "" && normalized == reading.Normalized(b)
}

func shareAnAuthor(a, b []string) bool {
	return slices.ContainsFunc(a, func(name string) bool {
		return slices.ContainsFunc(b, func(other string) bool { return isTheSameText(name, other) })
	})
}

func nobodyIsNamed(a, b []string) bool {
	return len(a) == 0 && len(b) == 0
}

func canBeOneFormat(a, b reading.Format) bool {
	if a == reading.FormatTheatre || b == reading.FormatTheatre {
		return false
	}
	return a == b || a == reading.FormatUnknown || b == reading.FormatUnknown
}
