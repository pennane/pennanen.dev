package books_test

import (
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/books"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
)

const (
	kafkaISBN10 = "9510427489"
	kafkaISBN13 = "9789510427484"
	camusISBN   = "9780141185132"
	ruttoISBN   = "9789511234562"
	addedInMay  = "2024-05-01"
	addedInJune = "2024-06-01"
)

func shelved(title string, authors ...string) books.ShelvedBook {
	return books.ShelvedBook{Title: title, Authors: authors, Format: reading.FormatPrint, DateAdded: addedInMay}
}

func withISBN(row books.ShelvedBook, isbn string) books.ShelvedBook {
	row.ISBN = isbn
	return row
}

func inFormat(row books.ShelvedBook, format reading.Format) books.ShelvedBook {
	row.Format = format
	return row
}

func addedOn(row books.ShelvedBook, date string) books.ShelvedBook {
	row.DateAdded = date
	return row
}

func importedFrom(itemID int64, row books.ShelvedBook) store.KnownBook {
	return store.KnownBook{
		ItemID:    itemID,
		Rows:      []record.Identity{{Source: record.SourceStoryGraph, ExternalID: "k" + string(rune('0'+itemID))}},
		RowISBN:   row.ISBN,
		RowTitle:  row.Title,
		RowFormat: row.Format,
		Title:     row.Title,
		Authors:   row.Authors,
		Format:    row.Format,
		WorkID:    100 + itemID,
		DateAdded: row.DateAdded,
	}
}

func addedByHand(itemID int64, title string, format reading.Format, authors ...string) store.KnownBook {
	return store.KnownBook{ItemID: itemID, Title: title, Format: format, Authors: authors, WorkID: 100 + itemID}
}

func corrected(book store.KnownBook, title, isbn string, format reading.Format) store.KnownBook {
	book.Title, book.ISBN, book.Format = title, isbn, format
	return book
}

func same(itemID int64) books.Recognised {
	return books.Recognised{Outcome: books.Same, ItemID: itemID}
}

func swapped(itemID int64) books.Recognised {
	return books.Recognised{Outcome: books.Swapped, Candidates: []int64{itemID}}
}

func ambiguous(itemIDs ...int64) books.Recognised {
	return books.Recognised{Outcome: books.Ambiguous, Candidates: itemIDs}
}

var isNew = books.Recognised{Outcome: books.New}

func TestRecognise(t *testing.T) {
	metamorphosis := shelved("The Metamorphosis", "Franz Kafka")
	muodonmuutos := shelved("Muodonmuutos", "Franz Kafka")
	plague := withISBN(shelved("The Plague", "Albert Camus"), camusISBN)
	rutto := withISBN(shelved("Rutto", "Albert Camus"), ruttoISBN)
	sharingAWork := func(book store.KnownBook, workID int64) store.KnownBook {
		book.WorkID = workID
		return book
	}

	cases := []struct {
		name  string
		rows  []books.ShelvedBook
		known []store.KnownBook
		want  []books.Recognised
	}{
		{
			"an isbn-10 finds the isbn-13 book",
			[]books.ShelvedBook{withISBN(shelved("Linna (uusi painos)", "F. Kafka"), kafkaISBN10)},
			[]store.KnownBook{importedFrom(1, withISBN(shelved("Linna", "Franz Kafka"), kafkaISBN13))},
			[]books.Recognised{same(1)},
		},
		{
			"an isbn finds a book added by hand with a hyphenated isbn",
			[]books.ShelvedBook{withISBN(shelved("Castle", "F. Kafka"), kafkaISBN13)},
			[]store.KnownBook{corrected(addedByHand(1, "", "", "Franz Kafka"), "Linna", "951-0-42748-9", reading.FormatPrint)},
			[]books.Recognised{same(1)},
		},
		{
			"books and rows without an isbn do not meet on its absence",
			[]books.ShelvedBook{shelved("Linna", "Franz Kafka")},
			[]store.KnownBook{addedByHand(1, "Rutto", reading.FormatPrint, "Albert Camus")},
			[]books.Recognised{isNew},
		},
		{
			"a title and one shared author match when the first author differs",
			[]books.ShelvedBook{shelved("Korppi ja kultakuoriainen", "Eero Ahmavaara", "Edgar Allan Poe")},
			[]store.KnownBook{addedByHand(1, "Korppi ja Kultakuoriainen!", reading.FormatPrint, "Edgar Allan Poe")},
			[]books.Recognised{same(1)},
		},
		{
			"one title by two authors is two books",
			[]books.ShelvedBook{shelved("Linna", "Franz Kafka")},
			[]store.KnownBook{importedFrom(1, shelved("Linna", "Someone Else"))},
			[]books.Recognised{isNew},
		},
		{
			"what the row said last time finds the book ap corrected",
			[]books.ShelvedBook{shelved("The Plague", "Albert Camus")},
			[]store.KnownBook{corrected(importedFrom(1, shelved("The Plague", "Albert Camus")), "Rutto", ruttoISBN, reading.FormatAudio)},
			[]books.Recognised{same(1)},
		},
		{
			"the row's own isbn finds the book ap corrected",
			[]books.ShelvedBook{plague},
			[]store.KnownBook{corrected(importedFrom(1, plague), "Rutto", ruttoISBN, reading.FormatPrint)},
			[]books.Recognised{same(1)},
		},
		{
			"a row changed to the edition ap chose finds its book",
			[]books.ShelvedBook{rutto},
			[]store.KnownBook{corrected(importedFrom(1, plague), "Rutto", ruttoISBN, reading.FormatPrint)},
			[]books.Recognised{same(1)},
		},
		{
			"both the old edition and the one ap chose are present, so one is another version",
			[]books.ShelvedBook{rutto, plague},
			[]store.KnownBook{corrected(importedFrom(1, plague), "Rutto", ruttoISBN, reading.FormatPrint)},
			[]books.Recognised{isNew, same(1)},
		},
		{
			"what a row said last time beats an edition chosen for another book",
			[]books.ShelvedBook{plague, rutto},
			[]store.KnownBook{corrected(importedFrom(1, plague), "Rutto", ruttoISBN, reading.FormatPrint), importedFrom(2, rutto)},
			[]books.Recognised{same(1), same(2)},
		},
		{
			"another version of a present book is new",
			[]books.ShelvedBook{metamorphosis, muodonmuutos},
			[]store.KnownBook{importedFrom(1, muodonmuutos)},
			[]books.Recognised{isNew, same(1)},
		},
		{
			"two present versions of one work stay two books",
			[]books.ShelvedBook{metamorphosis, muodonmuutos},
			[]store.KnownBook{sharingAWork(importedFrom(1, muodonmuutos), 9), sharingAWork(importedFrom(2, metamorphosis), 9)},
			[]books.Recognised{same(2), same(1)},
		},
		{
			"a title met by another row's isbn is a second version",
			[]books.ShelvedBook{withISBN(shelved("Rutto", "Albert Camus"), camusISBN), rutto},
			[]store.KnownBook{importedFrom(1, rutto)},
			[]books.Recognised{isNew, same(1)},
		},
		{
			"two books with the row's title are for ap to tell apart",
			[]books.ShelvedBook{shelved("Rutto", "Albert Camus")},
			[]store.KnownBook{addedByHand(2, "Rutto", reading.FormatPrint, "Albert Camus"), addedByHand(1, "Rutto", reading.FormatPrint, "Albert Camus")},
			[]books.Recognised{ambiguous(1, 2)},
		},
		{
			"two books with the row's isbn are for ap to tell apart",
			[]books.ShelvedBook{rutto},
			[]store.KnownBook{
				corrected(addedByHand(1, "", "", "Albert Camus"), "Rutto", ruttoISBN, reading.FormatPrint),
				corrected(addedByHand(2, "", "", "Albert Camus"), "Rutto", ruttoISBN, reading.FormatPrint),
			},
			[]books.Recognised{ambiguous(1, 2)},
		},
		{
			"two rows claiming one book are both for ap",
			[]books.ShelvedBook{shelved("Rutto", "Albert Camus"), shelved("RUTTO", "Albert Camus")},
			[]store.KnownBook{importedFrom(1, shelved("Rutto", "Albert Camus"))},
			[]books.Recognised{ambiguous(1), ambiguous(1)},
		},
		{
			"a book two rows claim by isbn is not given to a third by title",
			[]books.ShelvedBook{rutto, rutto, shelved("Rutto", "Albert Camus")},
			[]store.KnownBook{importedFrom(1, rutto)},
			[]books.Recognised{ambiguous(1), ambiguous(1), ambiguous(1)},
		},
		{
			"an ambiguous row is not picked up by its title",
			[]books.ShelvedBook{rutto, rutto},
			[]store.KnownBook{importedFrom(1, withISBN(plague, ruttoISBN)), addedByHand(2, "Rutto", reading.FormatPrint, "Albert Camus")},
			[]books.Recognised{ambiguous(1), ambiguous(1)},
		},
		{
			"a new row and a missing book by one author, added on one day, are a probable swap",
			[]books.ShelvedBook{rutto},
			[]store.KnownBook{importedFrom(1, plague)},
			[]books.Recognised{swapped(1)},
		},
		{
			"another day added is no swap",
			[]books.ShelvedBook{addedOn(rutto, addedInJune)},
			[]store.KnownBook{importedFrom(1, plague)},
			[]books.Recognised{isNew},
		},
		{
			"an unknown day added is no swap",
			[]books.ShelvedBook{addedOn(rutto, "")},
			[]store.KnownBook{importedFrom(1, addedOn(plague, ""))},
			[]books.Recognised{isNew},
		},
		{
			"another author added on the same day is no swap",
			[]books.ShelvedBook{muodonmuutos},
			[]store.KnownBook{importedFrom(1, plague)},
			[]books.Recognised{isNew},
		},
		{
			"two missing books by that author and day are for ap",
			[]books.ShelvedBook{rutto},
			[]store.KnownBook{importedFrom(1, plague), importedFrom(2, shelved("The Fall", "Albert Camus"))},
			[]books.Recognised{ambiguous(1, 2)},
		},
		{
			"two new rows for one missing book are for ap",
			[]books.ShelvedBook{rutto, shelved("Putoaminen", "Albert Camus")},
			[]store.KnownBook{importedFrom(1, plague)},
			[]books.Recognised{ambiguous(1), ambiguous(1)},
		},
		{
			"a present book is not missing",
			[]books.ShelvedBook{rutto, plague},
			[]store.KnownBook{importedFrom(1, plague)},
			[]books.Recognised{isNew, same(1)},
		},
		{
			"a book added by hand is never missing",
			[]books.ShelvedBook{rutto},
			[]store.KnownBook{{ItemID: 1, Title: "The Plague", Authors: []string{"Albert Camus"}, DateAdded: addedInMay}},
			[]books.Recognised{isNew},
		},
		{
			"an ambiguous book is not missing",
			[]books.ShelvedBook{plague, plague, rutto},
			[]store.KnownBook{importedFrom(1, plague)},
			[]books.Recognised{ambiguous(1), ambiguous(1), isNew},
		},
		{
			"a theatre entry matches no row",
			[]books.ShelvedBook{muodonmuutos},
			[]store.KnownBook{addedByHand(1, "Muodonmuutos", reading.FormatTheatre, "Franz Kafka")},
			[]books.Recognised{isNew},
		},
		{
			"a theatre entry matches no row of unknown format",
			[]books.ShelvedBook{inFormat(muodonmuutos, reading.FormatUnknown)},
			[]store.KnownBook{addedByHand(1, "Muodonmuutos", reading.FormatTheatre, "Franz Kafka")},
			[]books.Recognised{isNew},
		},
		{
			"a book ap made a theatre entry is not matched by title to its old row, but held as a swap",
			[]books.ShelvedBook{muodonmuutos},
			[]store.KnownBook{corrected(importedFrom(1, muodonmuutos), "Muodonmuutos", "", reading.FormatTheatre)},
			[]books.Recognised{swapped(1)},
		},
		{
			"an audio entry matches the audio row and not the print one",
			[]books.ShelvedBook{muodonmuutos, inFormat(muodonmuutos, reading.FormatAudio)},
			[]store.KnownBook{addedByHand(1, "Muodonmuutos", reading.FormatAudio, "Franz Kafka")},
			[]books.Recognised{isNew, same(1)},
		},
		{
			"print and e-book are two versions",
			[]books.ShelvedBook{inFormat(muodonmuutos, reading.FormatEBook)},
			[]store.KnownBook{addedByHand(1, "Muodonmuutos", reading.FormatPrint, "Franz Kafka")},
			[]books.Recognised{isNew},
		},
		{
			"an unknown format fits audio",
			[]books.ShelvedBook{inFormat(muodonmuutos, reading.FormatUnknown)},
			[]store.KnownBook{addedByHand(1, "Muodonmuutos", reading.FormatAudio, "Franz Kafka")},
			[]books.Recognised{same(1)},
		},
		{
			"of two books with the title, the one whose row said it wins",
			[]books.ShelvedBook{shelved("Rutto", "Albert Camus")},
			[]store.KnownBook{addedByHand(1, "Rutto", reading.FormatPrint, "Albert Camus"), importedFrom(2, shelved("Rutto", "Albert Camus"))},
			[]books.Recognised{same(2)},
		},
		{
			"of two books with the chosen title, the one holding a row wins",
			[]books.ShelvedBook{shelved("Rutto", "Albert Camus")},
			[]store.KnownBook{addedByHand(1, "Rutto", reading.FormatPrint, "Albert Camus"), corrected(importedFrom(2, shelved("The Plague", "Albert Camus")), "Rutto", "", reading.FormatPrint)},
			[]books.Recognised{same(2)},
		},
		{
			"an unchanged row without authors finds its book",
			[]books.ShelvedBook{shelved("Kalevala")},
			[]store.KnownBook{importedFrom(1, shelved("Kalevala"))},
			[]books.Recognised{same(1)},
		},
		{
			"a row without authors does not take an authored book",
			[]books.ShelvedBook{shelved("Kalevala")},
			[]store.KnownBook{importedFrom(1, shelved("Kalevala", "Elias Lönnrot"))},
			[]books.Recognised{isNew},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := books.Recognise(c.rows, c.known); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got  %+v\nwant %+v", got, c.want)
			}
		})
	}
}

func mixedShelf() ([]books.ShelvedBook, []store.KnownBook) {
	plague := withISBN(shelved("The Plague", "Albert Camus"), camusISBN)
	rutto := withISBN(shelved("Rutto", "Albert Camus"), ruttoISBN)
	castle := withISBN(shelved("Linna", "Franz Kafka"), kafkaISBN13)
	trial := shelved("Oikeusjuttu", "Franz Kafka")
	idiot := shelved("Idiootti", "Fyodor Dostoevsky")
	gambler := shelved("Pelurit", "Fyodor Dostoevsky")
	rows := []books.ShelvedBook{rutto, castle, castle, trial, idiot, shelved("Dune", "Frank Herbert")}
	known := []store.KnownBook{
		importedFrom(1, plague),
		importedFrom(2, castle),
		addedByHand(3, "Oikeusjuttu", reading.FormatPrint, "Franz Kafka"),
		addedByHand(4, "Oikeusjuttu", reading.FormatUnknown, "Franz Kafka"),
		importedFrom(5, gambler),
		importedFrom(6, shelved("Riivaajat", "Fyodor Dostoevsky")),
	}
	return rows, known
}

func TestRecogniseIgnoresTheOrderOfKnownBooks(t *testing.T) {
	rows, known := mixedShelf()
	want := []books.Recognised{swapped(1), ambiguous(2), ambiguous(2), ambiguous(3, 4), ambiguous(5, 6), isNew}
	shuffling := rand.New(rand.NewPCG(1, 2))
	for range 200 {
		shuffling.Shuffle(len(known), func(i, j int) { known[i], known[j] = known[j], known[i] })
		given := slices.Clone(known)
		if got := books.Recognise(rows, known); !reflect.DeepEqual(got, want) {
			t.Fatalf("known %+v\ngot  %+v\nwant %+v", known, got, want)
		}
		if !reflect.DeepEqual(known, given) {
			t.Fatal("the known books were reordered")
		}
	}
}

func TestRecogniseGivesNoBookToTwoRows(t *testing.T) {
	titles := []string{"Rutto", "The Plague", "Linna"}
	authors := [][]string{{"Albert Camus"}, {"Franz Kafka"}, {"Franz Kafka", "Albert Camus"}, nil}
	isbns := []string{"", camusISBN, ruttoISBN}
	formats := []reading.Format{reading.FormatUnknown, reading.FormatPrint, reading.FormatAudio}
	dice := rand.New(rand.NewPCG(3, 4))
	anyRow := func() books.ShelvedBook {
		return books.ShelvedBook{
			Title: titles[dice.IntN(len(titles))], Authors: authors[dice.IntN(len(authors))], ISBN: isbns[dice.IntN(len(isbns))],
			Format: formats[dice.IntN(len(formats))], DateAdded: []string{addedInMay, addedInJune}[dice.IntN(2)],
		}
	}
	for range 5000 {
		rows := []books.ShelvedBook{anyRow(), anyRow(), anyRow(), anyRow()}
		known := []store.KnownBook{}
		for itemID := range int64(3) {
			seen, chosen := anyRow(), anyRow()
			known = append(known, corrected(importedFrom(itemID+1, seen), chosen.Title, chosen.ISBN, chosen.Format))
		}
		namedBy := map[int64]int{}
		sameTo := map[int64]int{}
		for i, found := range books.Recognise(rows, known) {
			switch found.Outcome {
			case books.Same:
				sameTo[found.ItemID]++
				namedBy[found.ItemID]++
			case books.Swapped, books.Ambiguous:
				for _, candidate := range found.Candidates {
					namedBy[candidate]++
				}
			case books.New:
			default:
				t.Fatalf("row %d has outcome %q", i, found.Outcome)
			}
		}
		for itemID, claims := range sameTo {
			if claims != 1 || namedBy[itemID] != 1 {
				t.Fatalf("book %d is the same as %d rows and named by %d\nrows %+v\nknown %+v", itemID, claims, namedBy[itemID], rows, known)
			}
		}
	}
}
