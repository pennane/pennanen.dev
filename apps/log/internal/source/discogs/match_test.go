package discogs

import (
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
)

func named(name string, variations ...string) reading.DiscogsArtist {
	return reading.DiscogsArtist{Name: name, VariationsLookup: reading.NameVariationsLookedUp, NameVariations: variations}
}

func TestNormalizedIgnoresCaseAccentsAndPunctuation(t *testing.T) {
	if got, want := reading.Normalized("Beyoncé & Jay-Z"), reading.Normalized("beyonce and jay z"); got != want {
		t.Errorf("Normalized = %q, want %q", got, want)
	}
}

func TestAnAlbumMatchesOnArtistAndTitle(t *testing.T) {
	candidates := NewCandidates([]store.Known{{ItemID: 1, Title: "Wild Frontier", By: "Gary Moore"}})
	itemID, match := candidates.Album(named("Gary Moore (2)"), "Wild Frontier")
	if itemID != 1 || match != OneMatch {
		t.Errorf("Album = %d, %v", itemID, match)
	}
}

func TestAnAlbumMatchesAcrossEditionMarks(t *testing.T) {
	candidates := NewCandidates([]store.Known{{ItemID: 1, Title: "Master of Puppets (Remastered)", By: "Metallica"}})
	for _, title := range []string{"Master Of Puppets", "Master Of Puppets (Deluxe Edition)"} {
		if itemID, match := candidates.Album(named("Metallica"), title); itemID != 1 || match != OneMatch {
			t.Errorf("Album(%q) = %d, %v", title, itemID, match)
		}
	}
}

func TestTwoEqualCandidatesMatchNothing(t *testing.T) {
	candidates := NewCandidates([]store.Known{
		{ItemID: 1, Title: "Wild Frontier", By: "Gary Moore"},
		{ItemID: 2, Title: "Wild Frontier", By: "Gary Moore"},
	})
	if _, match := candidates.Album(named("Gary Moore"), "Wild Frontier"); match != NoMatch {
		t.Errorf("match = %v", match)
	}
}

func TestTheAlbumWinsOverItsTitleSingle(t *testing.T) {
	candidates := NewCandidates([]store.Known{
		{ItemID: 1, Title: "Good Lies", By: "Overmono", AlbumType: "album"},
		{ItemID: 2, Title: "Good Lies", By: "Overmono", AlbumType: "single"},
	})
	if itemID, match := candidates.Album(named("Overmono"), "Good Lies"); match != OneMatch || itemID != 1 {
		t.Errorf("item %d, match = %v", itemID, match)
	}
}

func TestADifferentArtistDoesNotMatch(t *testing.T) {
	candidates := NewCandidates([]store.Known{{ItemID: 1, Title: "Wild Frontier", By: "Gary Moore"}})
	if _, match := candidates.Album(named("Thin Lizzy"), "Wild Frontier"); match != NoMatch {
		t.Errorf("match = %v", match)
	}
}

func TestAnArtistMatchesOnName(t *testing.T) {
	candidates := NewCandidates([]store.Known{{ItemID: 3, Title: "ABBA"}})
	itemID, match := candidates.Artist(named("ABBA*"))
	if itemID != 3 || match != OneMatch {
		t.Errorf("Artist = %d, %v", itemID, match)
	}
}

func TestAParallelTitleByANameVariationFindsTheAlbum(t *testing.T) {
	candidates := NewCandidates([]store.Known{{ItemID: 1, Title: "ファンキー・スタッフ", By: "稲垣次郎とソウル・メディア"}})
	artist := named("Jiro Inagaki & Soul Media", "Jiro Inagaki And Soul Media", "稲垣次郎とソウル・メディア")
	if itemID, match := candidates.Album(artist, "Funky Stuff = ファンキー・スタッフ"); itemID != 1 || match != OneMatch {
		t.Errorf("Album = %d, %v", itemID, match)
	}
}

func TestAnArtistMatchesOnANameVariation(t *testing.T) {
	candidates := NewCandidates([]store.Known{{ItemID: 3, Title: "稲垣次郎とソウル・メディア"}})
	if itemID, match := candidates.Artist(named("Jiro Inagaki & Soul Media", "稲垣次郎とソウル・メディア")); itemID != 3 || match != OneMatch {
		t.Errorf("Artist = %d, %v", itemID, match)
	}
}

func TestTheNameIsTriedBeforeItsVariations(t *testing.T) {
	candidates := NewCandidates([]store.Known{{ItemID: 3, Title: "Soul Media"}, {ItemID: 4, Title: "稲垣次郎"}})
	if itemID, match := candidates.Artist(named("Soul Media", "稲垣次郎")); itemID != 3 || match != OneMatch {
		t.Errorf("Artist = %d, %v", itemID, match)
	}
}

func TestAVariationSharedByTwoArtistsMatchesNothing(t *testing.T) {
	candidates := NewCandidates([]store.Known{{ItemID: 3, Title: "稲垣次郎とソウル・メディア"}, {ItemID: 4, Title: "稲垣次郎"}})
	if _, match := candidates.Artist(named("Jiro Inagaki & Soul Media", "稲垣次郎とソウル・メディア", "稲垣次郎")); match != NoMatch {
		t.Errorf("match = %v", match)
	}
}

func TestAVariationInTheSameScriptMatchesNothing(t *testing.T) {
	candidates := NewCandidates([]store.Known{{ItemID: 3, Title: "Jiro Inagaki"}, {ItemID: 5, Title: "Funky Stuff", By: "Jiro Inagaki"}})
	artist := named("Jiro Inagaki & Soul Media", "Jiro Inagaki")
	if _, match := candidates.Artist(artist); match != NoMatch {
		t.Errorf("artist match = %v", match)
	}
	if _, match := candidates.Album(artist, "Funky Stuff"); match != NoMatch {
		t.Errorf("album match = %v", match)
	}
}

func TestTheWholeTitleIsTriedBeforeItsParallelTitles(t *testing.T) {
	candidates := NewCandidates([]store.Known{{ItemID: 1, Title: "E = MC²", By: "Mariah Carey"}, {ItemID: 2, Title: "MC²", By: "Mariah Carey"}})
	if itemID, match := candidates.Album(named("Mariah Carey"), "E = MC²"); itemID != 1 || match != OneMatch {
		t.Errorf("Album = %d, %v", itemID, match)
	}
}

func TestOnlyLatinLettersLoseTheirAccents(t *testing.T) {
	if reading.Normalized("Beyoncé") != reading.Normalized("Beyonce") {
		t.Errorf("latin accents are kept")
	}
	if reading.Normalized("ジロー") == reading.Normalized("シロー") {
		t.Errorf("voiced kana %q is merged with %q", reading.Normalized("ジロー"), reading.Normalized("シロー"))
	}
}
