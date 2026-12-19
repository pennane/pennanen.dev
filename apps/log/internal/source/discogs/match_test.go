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

func TestTwoEqualCandidatesMatchNothing(t *testing.T) {
	candidates := NewCandidates([]store.Known{
		{ItemID: 1, Title: "Wild Frontier", By: "Gary Moore"},
		{ItemID: 2, Title: "Wild Frontier", By: "Gary Moore"},
	})
	if _, match := candidates.Album("Gary Moore", "Wild Frontier"); match != NoMatch {
		t.Errorf("match = %v", match)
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
