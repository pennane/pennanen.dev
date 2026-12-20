package store_test

import (
	"slices"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/genre"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

const listedListens = 10000

func (l *listing) genredArtist(name string, plays int64, genres ...string) int64 {
	l.t.Helper()
	artistID := l.item(record.Identity{Source: record.SourceSpotifyArtist, ExternalID: name}, map[string]any{"id": name, "name": name, "genres": genres})
	auto, listened := store.Auto, kind.Listened
	if err := l.s.ChangeEntry(l.ctx, artistID, store.EntryChange{Status: &listened, Visibility: &auto}); err != nil {
		l.t.Fatal(err)
	}
	l.listens[artistID], l.plays[artistID] = listedListens, plays
	return artistID
}

func (l *listing) genres() *store.ArtistGenres {
	l.t.Helper()
	if err := l.s.ProposeAll(l.ctx); err != nil {
		l.t.Fatal(err)
	}
	got, err := l.s.ArtistGenres(l.ctx)
	if err != nil {
		l.t.Fatal(err)
	}
	return got
}

func genreNamed(t *testing.T, got *store.ArtistGenres, name string) genre.Genre {
	t.Helper()
	i := slices.IndexFunc(got.Genres, func(g genre.Genre) bool { return g.Name == name })
	if i < 0 {
		t.Fatalf("no genre %q in %+v", name, got.Genres)
	}
	return got.Genres[i]
}

func TestGenresCountOnlyListedArtists(t *testing.T) {
	l := newListing(t)
	hidden := l.genredArtist("hidden", 900, "rock")
	l.genredArtist("shown", 100, "rock")
	private := store.Private
	if err := l.s.ChangeEntry(l.ctx, hidden, store.EntryChange{Visibility: &private}); err != nil {
		t.Fatal(err)
	}

	got := l.genres()

	if rock := genreNamed(t, got, "rock"); rock.Plays != 100 || rock.Artists != 1 {
		t.Errorf("rock = %d plays by %d artists, want 100 by 1", rock.Plays, rock.Artists)
	}
	if _, named := got.Artists[hidden]; named {
		t.Errorf("the hidden artist is named: %+v", got.Artists)
	}
}

func TestGenreArtistsCarryTitleAndSlug(t *testing.T) {
	l := newListing(t)
	artist := l.genredArtist("Massive Attack", 100, "trip hop")

	got := l.genres()

	if top := genreNamed(t, got, "trip hop").Top; !slices.Equal(top, []int64{artist}) {
		t.Fatalf("top = %v, want the artist", top)
	}
	if named := got.Artists[artist]; named.Title != "Massive Attack" || named.Slug != "massive-attack" {
		t.Errorf("artist = %+v, want Massive Attack at massive-attack", named)
	}
}

func TestGenreArtistsCarryTheirPicture(t *testing.T) {
	l := newListing(t)
	picture := "https://i.scdn.co/image/massive"
	artist := l.item(record.Identity{Source: record.SourceSpotifyArtist, ExternalID: "massive"}, map[string]any{
		"id": "massive", "name": "Massive Attack", "genres": []string{"trip hop"},
		"images": []map[string]any{{"url": picture, "width": 640, "height": 640}},
	})
	auto, listened := store.Auto, kind.Listened
	if err := l.s.ChangeEntry(l.ctx, artist, store.EntryChange{Status: &listened, Visibility: &auto}); err != nil {
		t.Fatal(err)
	}
	l.listens[artist], l.plays[artist] = listedListens, 100

	if got := l.genres().Artists[artist].Picture; got != picture {
		t.Errorf("picture = %q, want %q", got, picture)
	}
}

func TestGenresShowAChangeMadeAfterTheyWereRead(t *testing.T) {
	l := newListing(t)
	hidden := l.genredArtist("hidden", 900, "rock")
	l.genredArtist("shown", 100, "rock")
	l.genres()
	private := store.Private
	if err := l.s.ChangeEntry(l.ctx, hidden, store.EntryChange{Visibility: &private}); err != nil {
		t.Fatal(err)
	}

	got, err := l.s.ArtistGenres(l.ctx)
	if err != nil {
		t.Fatal(err)
	}

	if rock := genreNamed(t, got, "rock"); rock.Plays != 100 {
		t.Errorf("rock = %d plays, want 100 once the artist is hidden", rock.Plays)
	}
}
