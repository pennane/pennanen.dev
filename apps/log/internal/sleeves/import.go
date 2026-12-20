package sleeves

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pennane/pennanen.dev/apps/log/internal/platform/images"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/discogs"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
)

type Mode string

const (
	Writing  Mode = "writing"
	Checking Mode = "checking"
)

type Outcome string

const (
	Set           Outcome = "set"
	WouldSet      Outcome = "would set"
	AlreadySet    Outcome = "already set"
	KeptAnother   Outcome = "kept ap's other photo"
	NoAlbum       Outcome = "no owned album"
	SeveralAlbums Outcome = "several owned albums"
	NotASleeve    Outcome = "not a sleeve photo"
)

type Line struct {
	File    string
	Artist  string
	Title   string
	Side    store.SleeveSide
	Outcome Outcome
	ItemID  int64
}

type Report []Line

const (
	frontSuffix  = "_0.jpg"
	backSuffix   = "_1.jpg"
	writtenSlash = ":"
	artistEnds   = "_"
	bothArtists  = " & "
)

type fileName struct {
	artist string
	title  string
	side   store.SleeveSide
}

func parseFileName(name string) (fileName, Outcome) {
	lower := strings.ToLower(name)
	var base string
	var side store.SleeveSide
	switch {
	case strings.HasSuffix(lower, frontSuffix):
		base, side = name[:len(name)-len(frontSuffix)], store.SleeveFront
	case strings.HasSuffix(lower, backSuffix):
		base, side = name[:len(name)-len(backSuffix)], store.SleeveBack
	default:
		return fileName{}, NotASleeve
	}
	base = strings.ReplaceAll(base, writtenSlash, "/")
	artist, title, hasArtist := strings.Cut(base, artistEnds)
	if !hasArtist {
		return fileName{title: base, side: side}, ""
	}
	return fileName{artist: artist, title: title, side: side}, ""
}

func normalizedTitle(title string) string {
	return discogs.Normalized(reading.ReleaseTitle(title))
}

func titlesOf(release store.OwnedRelease) []string {
	titles := []string{normalizedTitle(release.Title)}
	for _, parallel := range strings.Split(release.Title, " = ") {
		titles = append(titles, normalizedTitle(parallel))
	}
	return titles
}

func artistsOf(release store.OwnedRelease) []string {
	names := []string{discogs.Normalized(strings.Join(release.Artists, bothArtists))}
	for _, artist := range release.Artists {
		names = append(names, discogs.Normalized(artist))
	}
	return names
}

func (f fileName) fits(release store.OwnedRelease) bool {
	if !slices.Contains(titlesOf(release), normalizedTitle(f.title)) {
		return false
	}
	return f.artist == "" || slices.Contains(artistsOf(release), discogs.Normalized(f.artist))
}

func albumsFitting(f fileName, owned []store.OwnedAlbum) []int64 {
	fitting := []int64{}
	for _, album := range owned {
		if slices.ContainsFunc(album.Releases, f.fits) {
			fitting = append(fitting, album.ItemID)
		}
	}
	return fitting
}

func Import(ctx context.Context, st *store.Store, pictures *images.Store, dir string, mode Mode) (Report, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	owned, err := st.OwnedAlbums(ctx)
	if err != nil {
		return nil, err
	}
	report := Report{}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		line, err := importOne(ctx, st, pictures, filepath.Join(dir, entry.Name()), owned, mode)
		if err != nil {
			return report, fmt.Errorf("%s: %w", entry.Name(), err)
		}
		report = append(report, line)
	}
	return report, nil
}

func importOne(ctx context.Context, st *store.Store, pictures *images.Store, path string, owned []store.OwnedAlbum, mode Mode) (Line, error) {
	line := Line{File: filepath.Base(path)}
	name, refused := parseFileName(line.File)
	line.Artist, line.Title, line.Side = name.artist, name.title, name.side
	if refused != "" {
		line.Outcome = refused
		return line, nil
	}
	fitting := albumsFitting(name, owned)
	switch len(fitting) {
	case 0:
		line.Outcome = NoAlbum
		return line, nil
	case 1:
		line.ItemID = fitting[0]
	default:
		line.Outcome = SeveralAlbums
		return line, nil
	}
	body, err := os.ReadFile(path)
	if err != nil {
		return line, err
	}
	display, err := images.DisplaySize(body)
	if err != nil {
		return line, err
	}
	existing, err := st.SleeveOf(ctx, line.ItemID)
	if err != nil {
		return line, err
	}
	line.Outcome = outcomeOver(existing.Side(name.side), images.NameOf(body), images.NameOf(display), mode)
	if line.Outcome != Set {
		return line, nil
	}
	saved, err := pictures.SaveWithDisplaySize(ctx, body)
	if err != nil {
		return line, err
	}
	return line, st.SetSleevePhoto(ctx, line.ItemID, name.side, store.SleevePhoto{Original: saved.Original, Display: saved.Display})
}

func outcomeOver(existing *store.SleevePhoto, original, display string, mode Mode) Outcome {
	switch {
	case existing != nil && existing.Original == original && existing.Display == display:
		return AlreadySet
	case existing != nil:
		return KeptAnother
	case mode == Checking:
		return WouldSet
	}
	return Set
}

func (r Report) Print(w io.Writer) {
	for _, outcomes := range [][]Outcome{{Set, WouldSet, AlreadySet}, {KeptAnother}, {NoAlbum, SeveralAlbums, NotASleeve}} {
		for _, line := range r {
			if !slices.Contains(outcomes, line.Outcome) {
				continue
			}
			fmt.Fprintf(w, "%-22s %-5s %s\n", line.Outcome, line.Side, line.describe())
		}
	}
	counts := map[Outcome]int{}
	for _, line := range r {
		counts[line.Outcome]++
	}
	fmt.Fprintf(w, "\n%d files: %d set, %d would set, %d already set, %d kept, %d without an album, %d with several, %d not sleeve photos\n",
		len(r), counts[Set], counts[WouldSet], counts[AlreadySet], counts[KeptAnother], counts[NoAlbum], counts[SeveralAlbums], counts[NotASleeve])
}

func (l Line) describe() string {
	album := l.Title
	if l.Artist != "" {
		album = l.Artist + " – " + l.Title
	}
	if l.ItemID != 0 {
		return fmt.Sprintf("%s → album %d  (%s)", album, l.ItemID, l.File)
	}
	return fmt.Sprintf("%s  (%s)", album, l.File)
}
