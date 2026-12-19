package discogs

import (
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/store"
)

func TestNormalizedIgnoresCaseAccentsAndPunctuation(t *testing.T) {
	if got, want := Normalized("Beyoncé & Jay-Z"), Normalized("beyonce and jay z"); got != want {
		t.Errorf("Normalized = %q, want %q", got, want)
	}
}

func TestAnAlbumMatchesOnArtistAndTitle(t *testing.T) {
	candidates := NewCandidates([]store.Known{{ItemID: 1, Title: "Wild Frontier", By: "Gary Moore"}})
	itemID, match := candidates.Album("Gary Moore (2)", "Wild Frontier")
	if itemID != 1 || match != OneMatch {
		t.Errorf("Album = %d, %v", itemID, match)
	}
}

func TestAnAlbumMatchesAcrossEditionMarks(t *testing.T) {
	candidates := NewCandidates([]store.Known{{ItemID: 1, Title: "Master of Puppets (Remastered)", By: "Metallica"}})
	for _, title := range []string{"Master Of Puppets", "Master Of Puppets (Deluxe Edition)"} {
		if itemID, match := candidates.Album("Metallica", title); itemID != 1 || match != OneMatch {
			t.Errorf("Album(%q) = %d, %v", title, itemID, match)
		}
	}
}

func TestTwoEqualCandidatesMatchNothing(t *testing.T) {
	candidates := NewCandidates([]store.Known{
		{ItemID: 1, Title: "Wild Frontier", By: "Gary Moore"},
		{ItemID: 2, Title: "Wild Frontier", By: "Gary Moore"},
	})
	if _, match := candidates.Album("Gary Moore", "Wild Frontier"); match != NoMatch {
		t.Errorf("match = %v", match)
	}
}

func TestTheAlbumWinsOverItsTitleSingle(t *testing.T) {
	candidates := NewCandidates([]store.Known{
		{ItemID: 1, Title: "Good Lies", By: "Overmono", AlbumType: "album"},
		{ItemID: 2, Title: "Good Lies", By: "Overmono", AlbumType: "single"},
	})
	if itemID, match := candidates.Album("Overmono", "Good Lies"); match != OneMatch || itemID != 1 {
		t.Errorf("item %d, match = %v", itemID, match)
	}
}

func TestADifferentArtistDoesNotMatch(t *testing.T) {
	candidates := NewCandidates([]store.Known{{ItemID: 1, Title: "Wild Frontier", By: "Gary Moore"}})
	if _, match := candidates.Album("Thin Lizzy", "Wild Frontier"); match != NoMatch {
		t.Errorf("match = %v", match)
	}
}

func TestAnArtistMatchesOnName(t *testing.T) {
	candidates := NewCandidates([]store.Known{{ItemID: 3, Title: "ABBA"}})
	itemID, match := candidates.Artist("ABBA*")
	if itemID != 3 || match != OneMatch {
		t.Errorf("Artist = %d, %v", itemID, match)
	}
}
