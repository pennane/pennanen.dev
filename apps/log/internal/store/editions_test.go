package store_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
)

func TestEditionsTitledApartAreListedOnTheirAlbumOnceEach(t *testing.T) {
	l := newListing(t)
	for id, edition := range map[string]string{
		"e2": `{"id":"e2","name":"Master of Puppets (Remastered)","album_type":"album","release_date":"2017-04-14","total_tracks":8,"artists":[{"id":"m","name":"Metallica"}]}`,
		"e1": `{"id":"e1","name":"Master of Puppets","album_type":"album","release_date":"1986-03-03","artists":[{"id":"m","name":"Metallica"}]}`,
		"e3": `{"id":"e3","name":"Master of Puppets","album_type":"album","release_date":"1986-03-03","artists":[{"id":"m","name":"Metallica"}]}`,
	} {
		if err := l.s.PutClaim(l.ctx, record.Identity{Source: record.SourceSpotifyAlbum, ExternalID: id}, json.RawMessage(edition)); err != nil {
			t.Fatal(err)
		}
	}
	first, err := l.s.FindByIdentity(l.ctx, record.SourceSpotifyAlbum, "e1")
	if err != nil {
		t.Fatal(err)
	}
	second, err := l.s.FindByIdentity(l.ctx, record.SourceSpotifyAlbum, "e2")
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatalf("editions on items %d and %d", first, second)
	}

	got, err := l.s.EditionsOf(l.ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	want := []store.Edition{
		{Title: "Master of Puppets", Year: "1986", Link: "https://open.spotify.com/album/e1"},
		{Title: "Master of Puppets (Remastered)", Year: "2017", Tracks: 8, Link: "https://open.spotify.com/album/e2"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("editions = %+v, want %+v", got, want)
	}
}
