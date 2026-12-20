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
	want := []string{"Master of Puppets 1986 https://open.spotify.com/album/e1", "Master of Puppets (Remastered) 2017 https://open.spotify.com/album/e2"}
	var listed []string
	for _, edition := range got {
		listed = append(listed, edition.Title+" "+edition.Year+" "+edition.Link)
	}
	if !slices.Equal(listed, want) || got[1].Tracks != 8 {
		t.Fatalf("editions = %+v, want %v", got, want)
	}
}

func TestAnEditionListsTheLongestTracklistOfItsLookAlikesAndAnUnknownYearComesLast(t *testing.T) {
	l := newListing(t)
	for id, edition := range map[string]string{
		"e1": `{"id":"e1","name":"Ride the Lightning","album_type":"album","release_date":"1984-07-27","artists":[{"id":"m","name":"Metallica"}]}`,
		"e3": `{"id":"e3","name":"Ride the Lightning","album_type":"album","release_date":"1984-07-27","artists":[{"id":"m","name":"Metallica"}],"tracks":{"items":[{"id":"t1","name":"Fight Fire with Fire","disc_number":1,"track_number":1},{"id":"t2","name":"Ride the Lightning","disc_number":1,"track_number":2}]}}`,
		"e4": `{"id":"e4","name":"Ride the Lightning (Deluxe)","album_type":"album","artists":[{"id":"m","name":"Metallica"}]}`,
	} {
		if err := l.s.PutClaim(l.ctx, record.Identity{Source: record.SourceSpotifyAlbum, ExternalID: id}, json.RawMessage(edition)); err != nil {
			t.Fatal(err)
		}
	}
	album, err := l.s.FindByIdentity(l.ctx, record.SourceSpotifyAlbum, "e1")
	if err != nil {
		t.Fatal(err)
	}
	got, err := l.s.EditionsOf(l.ctx, album)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Year != "1984" || got[1].Year != "" {
		t.Fatalf("editions = %+v, want 1984 before the unknown year", got)
	}
	if len(got[0].Tracklist) != 2 || got[0].Tracklist[1].Title != "Ride the Lightning" {
		t.Errorf("tracklist = %+v, want the look-alike's two tracks", got[0].Tracklist)
	}
	if got[0].Standing != store.DefaultEdition || got[1].Standing != store.OtherEdition {
		t.Errorf("standings = %s, %s", got[0].Standing, got[1].Standing)
	}
}
