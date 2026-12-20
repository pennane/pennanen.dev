package world_test

import (
	"testing"
)

const (
	firstEdition  = `{"id":"e1","name":"This Is Happening","album_type":"album","artists":[{"id":"a","name":"Artist"}]}`
	secondEdition = `{"id":"e2","name":"This  is Happening","album_type":"album","artists":[{"id":"a","name":"Artist"}]}`
	singleOfIt    = `{"id":"s1","name":"This Is Happening","album_type":"single","artists":[{"id":"a","name":"Artist"}]}`
	otherArtists  = `{"id":"o1","name":"This Is Happening","album_type":"album","artists":[{"id":"z","name":"Other"}]}`
)

func TestANewEditionJoinsItsAlbum(t *testing.T) {
	f := newFixture(t)
	first := f.put("spotify-album:e1", firstEdition)
	f.settle(first)
	second := f.put("spotify-album:e2", secondEdition)
	f.settle(second)

	if f.itemOf(first) != f.itemOf(second) || f.count("item") != 1 {
		t.Fatalf("items = %d", f.count("item"))
	}
}

func TestEditionsSettledApartFoldIntoTheFirst(t *testing.T) {
	f := newFixture(t)
	first := f.put("spotify-album:e1", `{"id":"e1","name":"This Is Happening","artists":[{"id":"a","name":"Artist"}]}`)
	second := f.put("spotify-album:e2", `{"id":"e2","name":"This Is Happening","artists":[{"id":"a","name":"Artist"}]}`)
	f.settle(first)
	f.settle(second)
	kept := f.itemOf(first)
	if f.count("item") != 2 {
		t.Fatalf("items before = %d", f.count("item"))
	}

	f.put("spotify-album:e1", firstEdition)
	f.put("spotify-album:e2", secondEdition)
	report := f.settle(first, second)

	if f.itemOf(second) != kept || f.count("item") != 1 || len(report.Folds) != 1 {
		t.Fatalf("items = %d, folds = %+v", f.count("item"), report.Folds)
	}
	if _, slug := f.kindAndSlug(kept); slug != "this-is-happening" {
		t.Fatalf("slug = %q", slug)
	}
}

func TestAnEditionApWroteOnIsKeptWithTheShorterSlug(t *testing.T) {
	f := newFixture(t)
	first := f.put("spotify-album:e1", `{"id":"e1","name":"This Is Happening","artists":[{"id":"a","name":"Artist"}]}`)
	second := f.put("spotify-album:e2", `{"id":"e2","name":"This Is Happening","artists":[{"id":"a","name":"Artist"}]}`)
	f.settle(first)
	f.settle(second)
	written := f.itemOf(second)
	if _, err := f.db.Exec(`INSERT INTO status_choice (item_id, status, chosen_at) VALUES (?, 'loved', '2026-01-01T00:00:00Z')`, written); err != nil {
		t.Fatal(err)
	}

	f.put("spotify-album:e1", firstEdition)
	f.put("spotify-album:e2", secondEdition)
	f.settle(first, second)

	if f.itemOf(first) != written || f.count("item") != 1 {
		t.Fatalf("items = %d", f.count("item"))
	}
	if _, slug := f.kindAndSlug(written); slug != "this-is-happening" {
		t.Fatalf("slug = %q", slug)
	}
}

func TestTwoEditionsApWroteOnBothStayAsAnOverlap(t *testing.T) {
	f := newFixture(t)
	first := f.put("spotify-album:e1", `{"id":"e1","name":"This Is Happening","artists":[{"id":"a","name":"Artist"}]}`)
	second := f.put("spotify-album:e2", `{"id":"e2","name":"This Is Happening","artists":[{"id":"a","name":"Artist"}]}`)
	f.settle(first)
	f.settle(second)
	for _, id := range []int64{f.itemOf(first), f.itemOf(second)} {
		if _, err := f.db.Exec(`INSERT INTO status_choice (item_id, status, chosen_at) VALUES (?, 'loved', '2026-01-01T00:00:00Z')`, id); err != nil {
			t.Fatal(err)
		}
	}

	f.put("spotify-album:e1", firstEdition)
	f.put("spotify-album:e2", secondEdition)
	report := f.settle(first, second)

	if f.count("item") != 2 || len(report.Overlaps) != 1 || len(report.Folds) != 0 {
		t.Fatalf("items = %d, overlaps = %d, folds = %d", f.count("item"), len(report.Overlaps), len(report.Folds))
	}
}

func TestASingleOrAnotherArtistsAlbumOfTheSameTitleStaysApart(t *testing.T) {
	f := newFixture(t)
	album := f.put("spotify-album:e1", firstEdition)
	single := f.put("spotify-album:s1", singleOfIt)
	other := f.put("spotify-album:o1", otherArtists)
	f.settle(album, single, other)

	if f.count("item") != 3 {
		t.Fatalf("items = %d", f.count("item"))
	}
}

func TestADiscogsArtistMatchedOntoAnArtistFoldsIntoIt(t *testing.T) {
	f := newFixture(t)
	spotify := f.put("spotify-artist:a", `{"id":"a","name":"Artist"}`)
	f.settle(spotify)
	discogs := f.put("discogs-artist:3", `{"id":3,"name":"Artist (2)"}`)
	f.settle(discogs)
	kept := f.itemOf(spotify)
	if f.count("item") != 2 {
		t.Fatalf("items before = %d", f.count("item"))
	}

	matched := f.put("matched:discogs-artist:3", `{"about":["spotify-artist:a","discogs-artist:3"]}`)
	report := f.settle(matched)

	if f.itemOf(discogs) != kept || f.count("item") != 1 || len(report.Folds) != 1 {
		t.Fatalf("items = %d, folds = %+v", f.count("item"), report.Folds)
	}
}

func albumNamed(id, name string) string {
	return `{"id":"` + id + `","name":"` + name + `","album_type":"album","artists":[{"id":"a","name":"Artist"}]}`
}

func TestEditionsTitledApartByEditionMarksAreOneAlbum(t *testing.T) {
	for _, pair := range [][2]string{
		{"Master of Puppets", "Master of Puppets (Remastered)"},
		{"The Number of the Beast (1998 Remastered Edition)", "The Number of the Beast (2015 Remaster)"},
		{"Nevermind (Deluxe Edition)", "Nevermind (Remastered)"},
	} {
		f := newFixture(t)
		first := f.put("spotify-album:e1", albumNamed("e1", pair[0]))
		f.settle(first)
		second := f.put("spotify-album:e2", albumNamed("e2", pair[1]))
		f.settle(second)

		if f.itemOf(first) != f.itemOf(second) || f.count("item") != 1 {
			t.Errorf("%q and %q: items = %d", pair[0], pair[1], f.count("item"))
		}
	}
}

func TestReleasesTitledApartByOtherMarksStayApart(t *testing.T) {
	for _, pair := range [][2]string{
		{"Halo", "Halo (Urbandawn Remix)"},
		{"Crystal Castles", "Crystal Castles (II)"},
		{"Nirvana", "Nirvana (International Version)"},
		{"American Idiot", "American Idiot - The Original Broadway Cast Recording"},
		{"Fearless", "Fearless (Taylor's Version)"},
		{"Unplugged", "Unplugged (Acoustic Version)"},
		{"Unplugged", "Unplugged (Instrumental Version)"},
		{"Unplugged", "Unplugged (Demo Version)"},
		{"Unplugged", "Unplugged (Orchestral Version)"},
	} {
		f := newFixture(t)
		first := f.put("spotify-album:e1", albumNamed("e1", pair[0]))
		f.settle(first)
		second := f.put("spotify-album:e2", albumNamed("e2", pair[1]))
		f.settle(second)

		if f.itemOf(first) == f.itemOf(second) || f.count("item") != 2 {
			t.Errorf("%q and %q: items = %d", pair[0], pair[1], f.count("item"))
		}
	}
}

func TestReleasesTitledApartByCaseOrPunctuationAreOneAlbum(t *testing.T) {
	for _, pair := range [][2]string{
		{"leaving meaning.", "Leaving Meaning"},
		{"...And Justice for All", "…And Justice For All (Remastered)"},
		{"“Heroes” (2017 Remaster)", "Heroes (1999 Remaster)"},
		{"Let's Dance", "Let’s Dance (2018 Remaster)"},
	} {
		f := newFixture(t)
		first := f.put("spotify-album:e1", albumNamed("e1", pair[0]))
		f.settle(first)
		second := f.put("spotify-album:e2", albumNamed("e2", pair[1]))
		f.settle(second)

		if f.itemOf(first) != f.itemOf(second) || f.count("item") != 1 {
			t.Errorf("%q and %q: items = %d", pair[0], pair[1], f.count("item"))
		}
	}
}
