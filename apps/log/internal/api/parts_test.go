package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/spotify"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

func TestAnAlbumPageListsItsTracksInOrder(t *testing.T) {
	var st *store.Store
	srv := spotifyServer(t, func(s *store.Store) *spotify.Client { st = s; return nil })
	ctx := context.Background()
	album, err := st.CreateItemFromSource(ctx, kind.Album, "Beta", record.SourceSpotifyAlbum, "B", json.RawMessage(`{"id":"B","name":"Beta","tracks":{"items":[{"id":"t1","disc_number":1,"track_number":1},{"id":"t2","disc_number":1,"track_number":2}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	listAsPublic(t, st, album)
	second, _ := knowItem(ctx, st, record.Identity{Source: record.SourceSpotifyTrack, ExternalID: "I2"}, map[string]any{"id": "t2", "name": "Second"})
	first, _ := knowItem(ctx, st, record.Identity{Source: record.SourceSpotifyTrack, ExternalID: "I1"}, map[string]any{"id": "t1", "name": "First"})
	if first == 0 || second == 0 {
		t.Fatalf("tracks %d %d", first, second)
	}
	status, body := call(t, srv, "GET", "/public/items/album/beta", "", "")
	var item struct {
		Parts struct {
			Title string `json:"title"`
			Items []struct {
				Kind   string         `json:"kind"`
				Fields map[string]any `json:"fields"`
			} `json:"items"`
		} `json:"parts"`
	}
	if err := json.Unmarshal([]byte(body), &item); status != http.StatusOK || err != nil {
		t.Fatalf("%d %s %v", status, body, err)
	}
	parts := item.Parts.Items
	if item.Parts.Title != "tracks" || len(parts) != 2 || parts[0].Fields["title"] != "First" || parts[1].Fields["title"] != "Second" || parts[0].Kind != kind.Track {
		t.Errorf("parts %+v", item.Parts)
	}
}

func listAsPublic(t *testing.T, st *store.Store, itemID int64) {
	t.Helper()
	listened, public := kind.Listened, store.Public
	if err := st.ChangeEntry(context.Background(), itemID, store.EntryChange{Status: &listened, Visibility: &public}); err != nil {
		t.Fatal(err)
	}
}

func TestAnAlbumOffTheListHasNoPage(t *testing.T) {
	var st *store.Store
	srv := spotifyServer(t, func(s *store.Store) *spotify.Client { st = s; return nil })
	ctx := context.Background()
	album, err := st.CreateItemFromSource(ctx, kind.Album, "Beta", record.SourceSpotifyAlbum, "B", json.RawMessage(`{"id":"B","name":"Beta"}`))
	if err != nil {
		t.Fatal(err)
	}
	listened := kind.Listened
	if err := st.ChangeEntry(ctx, album, store.EntryChange{Status: &listened}); err != nil {
		t.Fatal(err)
	}
	if status, body := call(t, srv, "GET", "/public/items/album/beta", "", ""); status != http.StatusNotFound {
		t.Fatalf("an album never heard through has a page: %d %s", status, body)
	}
}

func play(t *testing.T, st *store.Store, trackID, at string) {
	t.Helper()
	o := record.Observation{About: record.Identity{Source: record.SourceSpotifyTrackID, ExternalID: trackID}, Source: record.SourceSpotify, Signal: record.SignalPlay, Key: "play:" + at + ":" + trackID, ObservedAt: at, Data: json.RawMessage(`{}`)}
	if _, err := st.Observe(context.Background(), o); err != nil {
		t.Fatal(err)
	}
}

type playHistoryJSON struct {
	Plays      int    `json:"plays"`
	FirstHeard string `json:"firstHeard"`
	LastPlayed string `json:"lastPlayed"`
	Days       []int  `json:"days"`
}

func albumWithTwoTracks(t *testing.T) (*store.Store, *httptest.Server) {
	t.Helper()
	var st *store.Store
	srv := spotifyServer(t, func(s *store.Store) *spotify.Client { st = s; return nil })
	ctx := context.Background()
	album, err := st.CreateItemFromSource(ctx, kind.Album, "Beta", record.SourceSpotifyAlbum, "B", json.RawMessage(`{"id":"B","name":"Beta","tracks":{"items":[{"id":"t1","disc_number":1,"track_number":1},{"id":"t2","disc_number":1,"track_number":2}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	listAsPublic(t, st, album)
	knowItem(ctx, st, record.Identity{Source: record.SourceSpotifyTrack, ExternalID: "I1"}, map[string]any{"id": "t1", "name": "First", "album": map[string]any{"name": "Beta"}})
	knowItem(ctx, st, record.Identity{Source: record.SourceSpotifyTrack, ExternalID: "I2"}, map[string]any{"id": "t2", "name": "Second"})
	return st, srv
}

func TestAnAlbumPageSumsItsTracksPlays(t *testing.T) {
	st, srv := albumWithTwoTracks(t)
	ctx := context.Background()
	first, _ := st.FindByIdentity(ctx, record.SourceSpotifyTrackID, "t1")
	listened := kind.Listened
	if err := st.ChangeEntry(ctx, first, store.EntryChange{Status: &listened}); err != nil {
		t.Fatal(err)
	}
	play(t, st, "t1", "2026-11-14T15:54:00.000Z")
	play(t, st, "t1", "2026-11-20T08:00:00.000Z")
	play(t, st, "t2", "2026-10-01T08:00:00.000Z")
	status, body := call(t, srv, "GET", "/public/items/album/beta", "", "")
	var item struct {
		PlayHistory *playHistoryJSON `json:"playHistory"`
		Parts       struct {
			Items []struct {
				Slug        string           `json:"slug"`
				PlayHistory *playHistoryJSON `json:"playHistory"`
			} `json:"items"`
		} `json:"parts"`
	}
	if err := json.Unmarshal([]byte(body), &item); status != http.StatusOK || err != nil {
		t.Fatalf("%d %s %v", status, body, err)
	}
	if h := item.PlayHistory; h == nil || h.Plays != 3 || h.FirstHeard != "2026-10" || h.LastPlayed != "2026-11-20" || len(h.Days) != 6 {
		t.Fatalf("album history = %+v", h)
	}
	parts := item.Parts.Items
	if len(parts) != 2 || parts[0].Slug == "" || parts[1].Slug != "" {
		t.Fatalf("parts = %+v, want a slug only for the public track", parts)
	}
	if p := parts[0].PlayHistory; p == nil || p.Plays != 2 || p.LastPlayed != "2026-11-20" || len(p.Days) != 4 {
		t.Fatalf("first track history = %+v", p)
	}
	if strings.Contains(body, "T15:54") {
		t.Fatalf("a play time reached the public page: %s", body)
	}
}

func TestAnAlbumWithoutPlaysHasNoPlayHistory(t *testing.T) {
	_, srv := albumWithTwoTracks(t)
	_, body := call(t, srv, "GET", "/public/items/album/beta", "", "")
	if strings.Contains(body, "playHistory") {
		t.Fatalf("body = %s, want no play history", body)
	}
}

func TestATrackPageNamesAnAlbumThatIsNotLogged(t *testing.T) {
	var st *store.Store
	srv := spotifyServer(t, func(s *store.Store) *spotify.Client { st = s; return nil })
	ctx := context.Background()
	track, err := knowItem(ctx, st, record.Identity{Source: record.SourceSpotifyTrack, ExternalID: "I9"}, map[string]any{"id": "t9", "name": "Lone", "album": map[string]any{"id": "Z", "name": "Zed"}})
	if err != nil {
		t.Fatal(err)
	}
	listened := kind.Listened
	if err := st.ChangeEntry(ctx, track, store.EntryChange{Status: &listened}); err != nil {
		t.Fatal(err)
	}
	play(t, st, "t9", "2026-11-14T15:54:00.000Z")
	view, err := st.GetItem(ctx, track)
	if err != nil {
		t.Fatal(err)
	}
	status, body := call(t, srv, "GET", "/public/items/track/"+view.Slug, "", "")
	var item struct {
		Fields      map[string]any   `json:"fields"`
		PlayHistory *playHistoryJSON `json:"playHistory"`
	}
	if err := json.Unmarshal([]byte(body), &item); status != http.StatusOK || err != nil {
		t.Fatalf("%d %s %v", status, body, err)
	}
	if item.Fields["album"] != "Zed" || item.PlayHistory == nil || item.PlayHistory.Plays != 1 || len(item.PlayHistory.Days) != 2 {
		t.Fatalf("track = %s", body)
	}
}

func TestATrackPageLinksItsLoggedAlbum(t *testing.T) {
	st, srv := albumWithTwoTracks(t)
	ctx := context.Background()
	first, _ := st.FindByIdentity(ctx, record.SourceSpotifyTrackID, "t1")
	listened := kind.Listened
	if err := st.ChangeEntry(ctx, first, store.EntryChange{Status: &listened}); err != nil {
		t.Fatal(err)
	}
	view, _ := st.GetItem(ctx, first)
	_, body := call(t, srv, "GET", "/public/items/track/"+view.Slug, "", "")
	var item struct {
		PartOf *struct {
			Kind  string `json:"kind"`
			Slug  string `json:"slug"`
			Title string `json:"title"`
		} `json:"partOf"`
	}
	if err := json.Unmarshal([]byte(body), &item); err != nil || item.PartOf == nil || item.PartOf.Kind != kind.Album || item.PartOf.Slug != "beta" || item.PartOf.Title != "Beta" {
		t.Fatalf("track = %s", body)
	}
}

func TestPublicUpdatedAtIsADay(t *testing.T) {
	_, srv := albumWithTwoTracks(t)
	_, body := call(t, srv, "GET", "/public/items/album/beta", "", "")
	var item struct {
		UpdatedAt string `json:"updatedAt"`
	}
	if err := json.Unmarshal([]byte(body), &item); err != nil || len(item.UpdatedAt) != len("2006-01-02") {
		t.Fatalf("updatedAt = %q, want a day", item.UpdatedAt)
	}
}

func TestAnArtistAndTheirAlbumLinkEachOther(t *testing.T) {
	var st *store.Store
	srv := spotifyServer(t, func(s *store.Store) *spotify.Client { st = s; return nil })
	ctx := context.Background()
	artist, err := st.CreateItemFromSource(ctx, kind.Artist, "Xena", record.SourceSpotifyArtist, "X", json.RawMessage(`{"id":"X","name":"Xena"}`))
	if err != nil {
		t.Fatal(err)
	}
	album, err := st.CreateItemFromSource(ctx, kind.Album, "Beta", record.SourceSpotifyAlbum, "B", json.RawMessage(`{"id":"B","name":"Beta","artists":[{"id":"X","name":"Xena"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	listAsPublic(t, st, artist)
	listAsPublic(t, st, album)
	_, body := call(t, srv, "GET", "/public/items/album/beta", "", "")
	var albumPage struct {
		By []struct {
			Kind string `json:"kind"`
			Slug string `json:"slug"`
		} `json:"by"`
	}
	if err := json.Unmarshal([]byte(body), &albumPage); err != nil || len(albumPage.By) != 1 || albumPage.By[0].Kind != kind.Artist || albumPage.By[0].Slug != "xena" {
		t.Fatalf("album = %s", body)
	}
	_, body = call(t, srv, "GET", "/public/items/artist/xena", "", "")
	var artistPage struct {
		Works []struct {
			Kind  string `json:"kind"`
			Shown int    `json:"shown"`
			Items []struct {
				Slug string `json:"slug"`
			} `json:"items"`
		} `json:"works"`
	}
	if err := json.Unmarshal([]byte(body), &artistPage); err != nil || len(artistPage.Works) != 1 || artistPage.Works[0].Kind != kind.Album || artistPage.Works[0].Shown != 1 || artistPage.Works[0].Items[0].Slug != "beta" {
		t.Fatalf("artist = %s", body)
	}
}

func TestAnArtistPageSumsTheirTracksPlays(t *testing.T) {
	var st *store.Store
	srv := spotifyServer(t, func(s *store.Store) *spotify.Client { st = s; return nil })
	ctx := context.Background()
	artist, err := st.CreateItemFromSource(ctx, kind.Artist, "Xena", record.SourceSpotifyArtist, "X", json.RawMessage(`{"id":"X","name":"Xena"}`))
	if err != nil {
		t.Fatal(err)
	}
	listAsPublic(t, st, artist)
	listened := kind.Listened
	knowItem(ctx, st, record.Identity{Source: record.SourceSpotifyTrack, ExternalID: "I1"}, map[string]any{"id": "t1", "name": "First", "artists": []any{map[string]any{"id": "X", "name": "Xena"}}})
	knowItem(ctx, st, record.Identity{Source: record.SourceSpotifyTrack, ExternalID: "I2"}, map[string]any{"id": "t2", "name": "Elsewhere", "artists": []any{map[string]any{"id": "Y", "name": "Yuri"}}})
	track, _ := st.FindByIdentity(ctx, record.SourceSpotifyTrackID, "t1")
	if err := st.ChangeEntry(ctx, track, store.EntryChange{Status: &listened}); err != nil {
		t.Fatal(err)
	}
	play(t, st, "t1", "2026-11-14T15:54:00.000Z")
	play(t, st, "t2", "2026-11-15T15:54:00.000Z")
	_, body := call(t, srv, "GET", "/public/items/artist/xena", "", "")
	var page struct {
		PlayHistory *playHistoryJSON `json:"playHistory"`
		Works       []struct {
			Items []struct {
				PlayHistory *playHistoryJSON `json:"playHistory"`
			} `json:"items"`
		} `json:"works"`
	}
	if err := json.Unmarshal([]byte(body), &page); err != nil || page.PlayHistory == nil || page.PlayHistory.Plays != 1 || page.PlayHistory.LastPlayed != "2026-11-14" {
		t.Fatalf("artist = %s", body)
	}
	if len(page.Works) != 1 || len(page.Works[0].Items) != 1 || page.Works[0].Items[0].PlayHistory == nil || page.Works[0].Items[0].PlayHistory.Plays != 1 {
		t.Fatalf("works = %s", body)
	}
}

func TestEachEditionCarriesItsOwnTracklistInReleaseOrderAndTheMostPlayedIsTheDefault(t *testing.T) {
	var st *store.Store
	srv := spotifyServer(t, func(s *store.Store) *spotify.Client { st = s; return nil })
	ctx := context.Background()
	for id, album := range map[string]string{
		"h1": `{"id":"h1","name":"Homework","album_type":"album","release_date":"1997-01-20","total_tracks":2,"artists":[{"id":"dp","name":"Daft Punk"}],"tracks":{"items":[{"id":"a1","name":"Daftendirek","duration_ms":165000,"disc_number":1,"track_number":1},{"id":"a2","name":"WDPK 83.7 FM","disc_number":1,"track_number":2}]}}`,
		"h2": `{"id":"h2","name":"Homework (25th Anniversary Edition)","album_type":"album","release_date":"2022-02-25","total_tracks":3,"artists":[{"id":"dp","name":"Daft Punk"}],"tracks":{"items":[{"id":"b1","name":"Daftendirek","disc_number":1,"track_number":1},{"id":"b2","name":"WDPK 83.7 FM","disc_number":1,"track_number":2},{"id":"b3","name":"Musique","disc_number":2,"track_number":1}]}}`,
	} {
		if err := st.PutClaim(ctx, record.Identity{Source: record.SourceSpotifyAlbum, ExternalID: id}, json.RawMessage(album)); err != nil {
			t.Fatal(err)
		}
	}
	album, err := st.FindByIdentity(ctx, record.SourceSpotifyAlbum, "h1")
	if err != nil {
		t.Fatal(err)
	}
	listAsPublic(t, st, album)
	listened := kind.Listened
	daftendirek, _ := knowItem(ctx, st, record.Identity{Source: record.SourceSpotifyTrack, ExternalID: "D1"}, map[string]any{"id": "a1", "name": "Daftendirek"})
	if err := st.ChangeEntry(ctx, daftendirek, store.EntryChange{Status: &listened}); err != nil {
		t.Fatal(err)
	}
	play(t, st, "b1", "2026-11-14T15:54:00.000Z")
	status, body := call(t, srv, "GET", "/public/items/album/homework", "", "")
	var item struct {
		Editions []struct {
			Title     string `json:"title"`
			Standing  string `json:"standing"`
			Tracklist []struct {
				Slug        string           `json:"slug"`
				Fields      map[string]any   `json:"fields"`
				PlayHistory *playHistoryJSON `json:"playHistory"`
			} `json:"tracklist"`
		} `json:"editions"`
	}
	if err := json.Unmarshal([]byte(body), &item); status != http.StatusOK || err != nil {
		t.Fatalf("%d %s %v", status, body, err)
	}
	if len(item.Editions) != 2 || item.Editions[0].Title != "Homework" || item.Editions[1].Title != "Homework (25th Anniversary Edition)" {
		t.Fatalf("editions = %+v", item.Editions)
	}
	if item.Editions[0].Standing != "other" || item.Editions[1].Standing != "default" {
		t.Errorf("standings = %s, %s, want the played anniversary edition as the default", item.Editions[0].Standing, item.Editions[1].Standing)
	}
	if anniversary := item.Editions[1].Tracklist; len(anniversary) != 3 || anniversary[2].Fields["title"] != "Musique" || anniversary[0].Slug != "" {
		t.Errorf("anniversary tracklist = %+v", anniversary)
	}
	original := item.Editions[0].Tracklist
	if len(original) != 2 || original[0].Slug == "" || original[0].Fields["title"] != "Daftendirek" || original[1].Slug != "" || original[1].Fields["duration"] != nil {
		t.Errorf("original tracklist = %+v", original)
	}
}
