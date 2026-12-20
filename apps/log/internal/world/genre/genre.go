package genre

import (
	"cmp"
	"maps"
	"slices"
	"strings"
)

const TopArtists = 5

const floorPerMille = 10

type Artist struct {
	ItemID int64
	Plays  int64
	Genres []string
}

type Part struct {
	Plays   int64   `json:"plays"`
	Artists int     `json:"artists"`
	Top     []int64 `json:"top"`
}

type Genre struct {
	Name   string `json:"name"`
	Parent string `json:"parent,omitempty"`
	Part
	Itself *Part `json:"itself,omitempty"`
}

type Tree struct {
	Plays  int64   `json:"plays"`
	Genres []Genre `json:"genres"`
}

type members map[int64]Artist

func (m members) part() Part {
	all := slices.Collect(maps.Values(m))
	slices.SortFunc(all, func(a, b Artist) int { return cmp.Or(cmp.Compare(b.Plays, a.Plays), cmp.Compare(a.ItemID, b.ItemID)) })
	part := Part{Artists: len(all), Top: []int64{}}
	for i, a := range all {
		part.Plays += a.Plays
		if i < TopArtists {
			part.Top = append(part.Top, a.ItemID)
		}
	}
	return part
}

func Build(artists []Artist) Tree {
	tagged := slices.DeleteFunc(slices.Clone(artists), func(a Artist) bool { return len(a.Genres) == 0 })
	parents := parentsOf(tagged)
	within := map[string]members{}
	itself := map[string]members{}
	var total int64
	for _, a := range tagged {
		total += a.Plays
		for _, name := range a.Genres {
			for _, g := range lineOf(name, parents) {
				if within[g] == nil {
					within[g] = members{}
				}
				within[g][a.ItemID] = a
			}
		}
		for _, name := range a.Genres {
			if hasNoSubgenreAmong(name, a.Genres, parents) {
				if itself[name] == nil {
					itself[name] = members{}
				}
				itself[name][a.ItemID] = a
			}
		}
	}
	tree := Tree{Plays: total, Genres: []Genre{}}
	for name, m := range within {
		part := m.part()
		if !aboveFloor(part.Plays, total) {
			continue
		}
		g := Genre{Name: name, Parent: parents[name], Part: part}
		if own := itself[name].part(); own.Artists > 0 && own.Plays < part.Plays && aboveFloor(own.Plays, total) {
			g.Itself = &own
		}
		tree.Genres = append(tree.Genres, g)
	}
	slices.SortFunc(tree.Genres, func(a, b Genre) int { return cmp.Or(cmp.Compare(b.Plays, a.Plays), cmp.Compare(a.Name, b.Name)) })
	return tree
}

func aboveFloor(plays, total int64) bool {
	return plays*1000 >= total*floorPerMille
}

func parentsOf(artists []Artist) map[string]string {
	known := map[string]struct{}{}
	for _, a := range artists {
		for _, name := range a.Genres {
			known[name] = struct{}{}
		}
	}
	for _, parent := range parentLinks {
		known[parent] = struct{}{}
	}
	parents := map[string]string{}
	for name := range known {
		if linked, found := parentLinks[name]; found {
			parents[name] = linked
			continue
		}
		if ending, found := longestKnownEnding(name, known); found {
			parents[name] = ending
		}
	}
	return parents
}

func longestKnownEnding(name string, known map[string]struct{}) (string, bool) {
	words := strings.Fields(name)
	for i := 1; i < len(words); i++ {
		ending := strings.Join(words[i:], " ")
		if _, found := known[ending]; found && ending != notAParent {
			return ending, true
		}
	}
	return "", false
}

func lineOf(name string, parents map[string]string) []string {
	line := []string{}
	for at := name; at != "" && !slices.Contains(line, at); at = parents[at] {
		line = append(line, at)
	}
	return line
}

func hasNoSubgenreAmong(name string, genres []string, parents map[string]string) bool {
	return !slices.ContainsFunc(genres, func(other string) bool {
		return other != name && slices.Contains(lineOf(other, parents), name)
	})
}
