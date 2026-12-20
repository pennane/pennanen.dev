package discogs

import (
	"slices"
	"strings"
	"unicode"

	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

type Match int

const (
	NoMatch Match = iota
	OneMatch
)

type albumKey struct {
	by    string
	title string
}

type albumCandidate struct {
	itemID    int64
	albumType string
}

type Candidates struct {
	albums  map[albumKey][]albumCandidate
	artists map[string][]int64
}

func Normalized(s string) string {
	withoutMarks, _, _ := transform.String(transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn))), s)
	spelledOut := strings.ReplaceAll(strings.ToLower(withoutMarks), "&", " and ")
	words := strings.FieldsFunc(spelledOut, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	return strings.Join(words, " ")
}

func normalizedArtist(name string) string {
	return Normalized(reading.DiscogsArtistName(strings.TrimSpace(name)))
}

func normalizedAlbumTitle(title string) string {
	return Normalized(reading.ReleaseTitle(title))
}

func NewCandidates(known []store.Known) Candidates {
	c := Candidates{albums: map[albumKey][]albumCandidate{}, artists: map[string][]int64{}}
	for _, k := range known {
		if k.By != "" {
			key := albumKey{by: Normalized(k.By), title: normalizedAlbumTitle(k.Title)}
			c.albums[key] = withAlbum(c.albums[key], albumCandidate{itemID: k.ItemID, albumType: k.AlbumType})
		}
		name := Normalized(k.Title)
		c.artists[name] = withItem(c.artists[name], k.ItemID)
	}
	return c
}

func withItem(itemIDs []int64, itemID int64) []int64 {
	if slices.Contains(itemIDs, itemID) {
		return itemIDs
	}
	return append(itemIDs, itemID)
}

func withAlbum(candidates []albumCandidate, candidate albumCandidate) []albumCandidate {
	if slices.ContainsFunc(candidates, func(c albumCandidate) bool { return c.itemID == candidate.itemID }) {
		return candidates
	}
	return append(candidates, candidate)
}

func itemsOf(candidates []albumCandidate) []int64 {
	itemIDs := []int64{}
	for _, c := range candidates {
		itemIDs = append(itemIDs, c.itemID)
	}
	return itemIDs
}

func theAlbumAmongItsSingles(candidates []albumCandidate) []albumCandidate {
	return slices.DeleteFunc(slices.Clone(candidates), func(c albumCandidate) bool { return c.albumType != kind.AlbumTypeAlbum })
}

func onlyOne(itemIDs []int64) (int64, Match) {
	if len(itemIDs) != 1 {
		return 0, NoMatch
	}
	return itemIDs[0], OneMatch
}

const parallelTitleSeparator = " = "

func underNameElseVariations[C any](artist reading.DiscogsArtist, found func(name string) []C, with func([]C, C) []C) []C {
	if byName := found(artist.Name); len(byName) > 0 {
		return byName
	}
	var byVariations []C
	for _, variation := range artist.NameVariations {
		for _, candidate := range found(variation) {
			byVariations = with(byVariations, candidate)
		}
	}
	return byVariations
}

func (c Candidates) Album(artist reading.DiscogsArtist, title string) (int64, Match) {
	candidates := underNameElseVariations(artist, func(name string) []albumCandidate {
		var found []albumCandidate
		for _, parallelTitle := range strings.Split(title, parallelTitleSeparator) {
			for _, candidate := range c.albums[albumKey{by: normalizedArtist(name), title: normalizedAlbumTitle(parallelTitle)}] {
				found = withAlbum(found, candidate)
			}
		}
		return found
	}, withAlbum)
	if itemID, match := onlyOne(itemsOf(candidates)); match == OneMatch {
		return itemID, match
	}
	return onlyOne(itemsOf(theAlbumAmongItsSingles(candidates)))
}

func (c Candidates) Artist(artist reading.DiscogsArtist) (int64, Match) {
	return onlyOne(underNameElseVariations(artist, func(name string) []int64 {
		return c.artists[normalizedArtist(name)]
	}, withItem))
}
