package genre

import (
	"slices"
	"testing"
)

func artist(id int64, plays int64, genres ...string) Artist {
	return Artist{ItemID: id, Plays: plays, Genres: genres}
}

func found(t *testing.T, tree Tree, name string) Genre {
	t.Helper()
	i := slices.IndexFunc(tree.Genres, func(g Genre) bool { return g.Name == name })
	if i < 0 {
		t.Fatalf("no genre %q in %+v", name, tree.Genres)
	}
	return tree.Genres[i]
}

func missing(t *testing.T, tree Tree, name string) {
	t.Helper()
	if slices.ContainsFunc(tree.Genres, func(g Genre) bool { return g.Name == name }) {
		t.Fatalf("genre %q should not be in the tree", name)
	}
}

func TestAGenreSitsUnderTheGenreItEndsWith(t *testing.T) {
	tree := Build([]Artist{artist(1, 10, "finnish pop"), artist(2, 10, "pop")})
	if got := found(t, tree, "finnish pop").Parent; got != "pop" {
		t.Fatalf("parent = %q, want pop", got)
	}
	if got := found(t, tree, "pop").Parent; got != "" {
		t.Fatalf("pop parent = %q, want none", got)
	}
}

func TestTheLongestEndingWins(t *testing.T) {
	tree := Build([]Artist{artist(1, 10, "west coast hip hop"), artist(2, 10, "hip hop"), artist(3, 10, "coast hip hop")})
	if got := found(t, tree, "west coast hip hop").Parent; got != "coast hip hop" {
		t.Fatalf("parent = %q, want coast hip hop", got)
	}
}

func TestAnEndingNobodyIsTaggedWithIsNoParent(t *testing.T) {
	tree := Build([]Artist{artist(1, 10, "finnish pop")})
	if got := found(t, tree, "finnish pop").Parent; got != "" {
		t.Fatalf("parent = %q, want none", got)
	}
	missing(t, tree, "pop")
}

func TestAParentLinkPlacesAGenreTheEndingsMiss(t *testing.T) {
	tree := Build([]Artist{artist(1, 10, "bebop")})
	if got := found(t, tree, "bebop").Parent; got != "jazz" {
		t.Fatalf("parent = %q, want jazz", got)
	}
	if got := found(t, tree, "jazz").Plays; got != 10 {
		t.Fatalf("jazz plays = %d, want 10", got)
	}
}

func TestMusicIsNeverAParent(t *testing.T) {
	tree := Build([]Artist{artist(1, 10, "dance music"), artist(2, 10, "music")})
	if got := found(t, tree, "dance music").Parent; got == "music" {
		t.Fatalf("dance music sits under music")
	}
}

func TestAnArtistCountsOnceInAGenre(t *testing.T) {
	tree := Build([]Artist{artist(1, 10, "art rock", "hard rock", "rock")})
	rock := found(t, tree, "rock")
	if rock.Plays != 10 || rock.Artists != 1 {
		t.Fatalf("rock = %d plays by %d artists, want 10 by 1", rock.Plays, rock.Artists)
	}
}

func TestItselfHoldsArtistsTaggedWithNoSubgenre(t *testing.T) {
	tree := Build([]Artist{artist(1, 30, "pop"), artist(2, 20, "pop", "finnish pop"), artist(3, 50, "finnish pop")})
	pop := found(t, tree, "pop")
	if pop.Plays != 100 {
		t.Fatalf("pop plays = %d, want 100", pop.Plays)
	}
	if pop.Itself == nil || pop.Itself.Plays != 30 || pop.Itself.Artists != 1 || !slices.Equal(pop.Itself.Top, []int64{1}) {
		t.Fatalf("pop itself = %+v, want artist 1 with 30 plays", pop.Itself)
	}
}

func TestShareIsOfPlaysByArtistsWithGenres(t *testing.T) {
	tree := Build([]Artist{artist(1, 30, "pop"), artist(2, 70, "rock"), artist(3, 500)})
	if tree.Plays != 100 {
		t.Fatalf("plays = %d, want 100", tree.Plays)
	}
}

func TestGenresUnderTheFloorAreLeftOut(t *testing.T) {
	tree := Build([]Artist{artist(1, 990, "rock"), artist(2, 9, "polka"), artist(3, 1, "rock", "noise rock")})
	missing(t, tree, "polka")
	missing(t, tree, "noise rock")
	if rock := found(t, tree, "rock"); rock.Plays != 991 {
		t.Fatalf("rock plays = %d, want 991", rock.Plays)
	}
}

func TestItselfUnderTheFloorIsLeftOut(t *testing.T) {
	tree := Build([]Artist{artist(1, 5, "pop"), artist(2, 995, "finnish pop")})
	if itself := found(t, tree, "pop").Itself; itself != nil {
		t.Fatalf("pop itself = %+v, want none", itself)
	}
}

func TestTopArtistsAreTheMostPlayedFirst(t *testing.T) {
	artists := []Artist{}
	for id := int64(1); id <= 7; id++ {
		artists = append(artists, artist(id, id*10, "rock"))
	}
	got := found(t, Build(artists), "rock").Top
	if want := []int64{7, 6, 5, 4, 3}; !slices.Equal(got, want) {
		t.Fatalf("top = %v, want %v", got, want)
	}
}

func TestGenresComeMostPlayedFirst(t *testing.T) {
	tree := Build([]Artist{artist(1, 10, "pop"), artist(2, 30, "rock"), artist(3, 20, "jazz")})
	names := []string{}
	for _, g := range tree.Genres {
		names = append(names, g.Name)
	}
	if want := []string{"rock", "jazz", "pop"}; !slices.Equal(names, want) {
		t.Fatalf("order = %v, want %v", names, want)
	}
}

func TestParentLinksMakeNoLoops(t *testing.T) {
	for from := range parentLinks {
		seen := map[string]bool{from: true}
		for at := parentLinks[from]; at != ""; at = parentLinks[at] {
			if seen[at] {
				t.Fatalf("parent links loop through %q", at)
			}
			seen[at] = true
		}
	}
}

func TestAGenreWithNoSubgenresHasNoItself(t *testing.T) {
	tree := Build([]Artist{artist(1, 10, "rock")})
	if itself := found(t, tree, "rock").Itself; itself != nil {
		t.Fatalf("rock itself = %+v, want none", itself)
	}
}
