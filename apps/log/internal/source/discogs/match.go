package discogs

import (
	"slices"
	"strings"
	"unicode"

	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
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

func withoutLatinAccents(s string) string {
	var kept []rune
	base := ' '
	for _, r := range norm.NFD.String(s) {
		if unicode.Is(unicode.Mn, r) && unicode.Is(unicode.Latin, base) {
			continue
		}
		if !unicode.Is(unicode.Mn, r) {
			base = r
		}
		kept = append(kept, r)
	}
	return norm.NFC.String(string(kept))
}

func Normalized(s string) string {
	withoutMarks := withoutLatinAccents(s)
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

var scripts = map[string]*unicode.RangeTable{
	"latin": unicode.Latin, "cyrillic": unicode.Cyrillic, "greek": unicode.Greek,
	"han": unicode.Han, "hiragana": unicode.Hiragana, "katakana": unicode.Katakana,
	"hangul": unicode.Hangul, "arabic": unicode.Arabic, "hebrew": unicode.Hebrew, "thai": unicode.Thai,
}

func scriptsOf(name string) map[string]struct{} {
	found := map[string]struct{}{}
	for _, r := range name {
		for script, table := range scripts {
			if unicode.Is(table, r) {
				found[script] = struct{}{}
			}
		}
	}
	return found
}

func inAnotherScript(name, variation string) bool {
	ofName, ofVariation := scriptsOf(name), scriptsOf(variation)
	if len(ofVariation) == 0 {
		return false
	}
	for script := range ofVariation {
		if _, shared := ofName[script]; shared {
			return false
		}
	}
	return true
}

func underNameElseVariations[C any](artist reading.DiscogsArtist, found func(name string) []C, with func([]C, C) []C) []C {
	if byName := found(artist.Name); len(byName) > 0 {
		return byName
	}
	var byVariations []C
	for _, variation := range artist.NameVariations {
		if !inAnotherScript(artist.Name, variation) {
			continue
		}
		for _, candidate := range found(variation) {
			byVariations = with(byVariations, candidate)
		}
	}
	return byVariations
}

func (c Candidates) Album(artist reading.DiscogsArtist, title string) (int64, Match) {
	candidates := underNameElseVariations(artist, func(name string) []albumCandidate {
		by := normalizedArtist(name)
		if whole := c.albums[albumKey{by: by, title: normalizedAlbumTitle(title)}]; len(whole) > 0 {
			return whole
		}
		var found []albumCandidate
		for _, parallelTitle := range strings.Split(title, parallelTitleSeparator) {
			for _, candidate := range c.albums[albumKey{by: by, title: normalizedAlbumTitle(parallelTitle)}] {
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
