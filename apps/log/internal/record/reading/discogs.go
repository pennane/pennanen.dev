package reading

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type DiscogsCredit struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type DiscogsFormat struct {
	Name         string   `json:"name"`
	Quantity     string   `json:"qty"`
	Descriptions []string `json:"descriptions"`
}

type DiscogsLabel struct {
	Name            string `json:"name"`
	CatalogueNumber string `json:"catno"`
}

type DiscogsRelease struct {
	ID           int64           `json:"id"`
	MasterID     int64           `json:"masterId,omitempty"`
	Title        string          `json:"title"`
	Artists      []DiscogsCredit `json:"artists"`
	Year         int             `json:"year,omitempty"`
	OriginalYear int             `json:"originalYear,omitempty"`
	Formats      []DiscogsFormat `json:"formats"`
	Labels       []DiscogsLabel  `json:"labels"`
	CoverURL     string          `json:"coverUrl,omitempty"`
}

type NameVariationsLookup string

const (
	NameVariationsNotLookedUp NameVariationsLookup = ""
	NameVariationsLookedUp    NameVariationsLookup = "looked-up"
)

type DiscogsArtist struct {
	ID               int64                `json:"id"`
	Name             string               `json:"name"`
	VariationsLookup NameVariationsLookup `json:"nameVariationsLookup,omitempty"`
	NameVariations   []string             `json:"nameVariations,omitempty"`
}

type DiscogsTake struct {
	InstanceID int64  `json:"instanceId"`
	ReleaseID  int64  `json:"releaseId"`
	DateAdded  string `json:"dateAdded"`
	Folder     string `json:"folder,omitempty"`
}

const (
	discogsSite       = "https://www.discogs.com/"
	discogsSevenInch  = `7"`
	discogsDescSingle = "Single"
	discogsDescAlbum  = "Album"
	discogsDescComp   = "Compilation"
	dayLength         = len("2006-01-02")
)

var (
	discogsNumberedSuffix = regexp.MustCompile(`\s\(\d+\)$`)
	discogsSizeFormats    = []string{"LP", `7"`, `10"`, `12"`}
)

func (r DiscogsRelease) Link() string {
	return discogsSite + "release/" + strconv.FormatInt(r.ID, 10)
}

func (a DiscogsArtist) Link() string {
	return discogsSite + "artist/" + strconv.FormatInt(a.ID, 10)
}

func DiscogsArtistName(name string) string {
	name = strings.TrimSuffix(name, "*")
	return discogsNumberedSuffix.ReplaceAllString(name, "")
}

func (r DiscogsRelease) released() int {
	if r.OriginalYear > 0 {
		return r.OriginalYear
	}
	return r.Year
}

func (r DiscogsRelease) albumType() string {
	hasDescription := func(description string) bool {
		return slices.ContainsFunc(r.Formats, func(f DiscogsFormat) bool {
			return slices.Contains(f.Descriptions, description)
		})
	}
	isSevenInch := slices.ContainsFunc(r.Formats, func(f DiscogsFormat) bool {
		return f.Name == discogsSevenInch || slices.Contains(f.Descriptions, discogsSevenInch)
	})
	switch {
	case hasDescription(discogsDescComp):
		return "compilation"
	case hasDescription(discogsDescSingle):
		return "single"
	case isSevenInch && !hasDescription(discogsDescAlbum):
		return "single"
	}
	return "album"
}

func (f DiscogsFormat) label() string {
	label := f.Name
	for _, description := range f.Descriptions {
		if slices.Contains(discogsSizeFormats, description) {
			label = description
			break
		}
	}
	if f.Quantity != "" && f.Quantity != "1" {
		return f.Quantity + "×" + label
	}
	return label
}

func (r DiscogsRelease) format() string {
	labels := make([]string, 0, len(r.Formats))
	for _, f := range r.Formats {
		labels = append(labels, f.label())
	}
	return strings.Join(labels, " + ")
}

func readDiscogsRelease(raw json.RawMessage) (map[string]any, error) {
	var release DiscogsRelease
	if err := json.Unmarshal(raw, &release); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(release.Artists))
	ids := make([]string, 0, len(release.Artists))
	for _, artist := range release.Artists {
		names = append(names, DiscogsArtistName(artist.Name))
		ids = append(ids, strconv.FormatInt(artist.ID, 10))
	}
	values := map[string]any{
		"title":      release.Title,
		"artists":    names,
		"artist_ids": ids,
		"album_type": release.albumType(),
		"format":     release.format(),
		"link":       release.Link(),
	}
	if released := release.released(); released > 0 {
		values["released"] = fmt.Sprintf("%04d", released)
	}
	if release.Year > 0 {
		values["pressing_year"] = fmt.Sprintf("%04d", release.Year)
	}
	if len(release.Labels) > 0 {
		values["label"] = release.Labels[0].Name
		values["catalogue_number"] = release.Labels[0].CatalogueNumber
	}
	if release.CoverURL != "" {
		values["cover"] = release.CoverURL
	}
	return withoutEmpty(values), nil
}

func readDiscogsArtist(raw json.RawMessage) (map[string]any, error) {
	var artist DiscogsArtist
	if err := json.Unmarshal(raw, &artist); err != nil {
		return nil, err
	}
	return withoutEmpty(map[string]any{"title": DiscogsArtistName(artist.Name), "link": artist.Link()}), nil
}

func readDiscogsTake(raw json.RawMessage) (map[string]any, error) {
	var take DiscogsTake
	if err := json.Unmarshal(raw, &take); err != nil {
		return nil, err
	}
	day := take.DateAdded
	if len(day) > dayLength {
		day = day[:dayLength]
	}
	return withoutEmpty(map[string]any{
		"release_id": strconv.FormatInt(take.ReleaseID, 10),
		"date_added": day,
		"folder":     take.Folder,
	}), nil
}
