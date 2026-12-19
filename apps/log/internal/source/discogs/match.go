package discogs

import (
	"slices"
	"strings"
	"unicode"

	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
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

type Candidates struct {
	albums  map[albumKey][]int64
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
	c := Candidates{albums: map[albumKey][]int64{}, artists: map[string][]int64{}}
	for _, k := range known {
		if k.By != "" {
			key := albumKey{by: Normalized(k.By), title: normalizedAlbumTitle(k.Title)}
			c.albums[key] = withItem(c.albums[key], k.ItemID)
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

func onlyOne(itemIDs []int64) (int64, Match) {
	if len(itemIDs) != 1 {
		return 0, NoMatch
	}
	return itemIDs[0], OneMatch
}

func (c Candidates) Album(artist, title string) (int64, Match) {
	return onlyOne(c.albums[albumKey{by: normalizedArtist(artist), title: normalizedAlbumTitle(title)}])
}

func (c Candidates) Artist(name string) (int64, Match) {
	return onlyOne(c.artists[normalizedArtist(name)])
}
