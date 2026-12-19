package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

var (
	wildFrontierOnSpotify = record.Identity{Source: record.SourceSpotifyAlbum, ExternalID: "wf"}
	garyMooreOnSpotify    = record.Identity{Source: record.SourceSpotifyArtist, ExternalID: "gm"}
	wildFrontierPressing  = record.Identity{Source: record.SourceDiscogsRelease, ExternalID: "21"}
)

func knowSpotifyWildFrontier(t *testing.T, s *store.Store) (albumID, artistID int64) {
	t.Helper()
	ctx := context.Background()
	artistID, err := knowItem(ctx, s, garyMooreOnSpotify, map[string]any{"id": "gm", "name": "Gary Moore"})
	if err != nil {
		t.Fatal(err)
	}
	albumID, err = knowItem(ctx, s, wildFrontierOnSpotify, map[string]any{
		"id": "wf", "name": "Wild Frontier", "album_type": "album",
		"artists": []map[string]string{{"id": "gm", "name": "Gary Moore"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return albumID, artistID
}

func knowWildFrontierPressing(t *testing.T, s *store.Store) int64 {
	t.Helper()
	pressingID, err := knowItem(context.Background(), s, wildFrontierPressing, reading.DiscogsRelease{
		ID: 21, Title: "Wild Frontier", Artists: []reading.DiscogsCredit{{ID: 3, Name: "Gary Moore (2)"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return pressingID
}

func requireItemGone(t *testing.T, s *store.Store, itemID int64) {
	t.Helper()
	if _, err := s.GetItem(context.Background(), itemID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("item %d still there: %v", itemID, err)
	}
}

func requireItemKept(t *testing.T, s *store.Store, itemID int64) {
	t.Helper()
	if _, err := s.GetItem(context.Background(), itemID); err != nil {
		t.Errorf("item %d: %v", itemID, err)
	}
}

func TestMatchOntoFoldsADiscogsOnlyAlbumIntoTheSpotifyAlbum(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	albumID, _ := knowSpotifyWildFrontier(t, s)
	pressingID := knowWildFrontierPressing(t, s)
	if pressingID == albumID {
		t.Fatalf("pressing already on the spotify album")
	}
	if err := s.MatchOnto(ctx, wildFrontierPressing, albumID); err != nil {
		t.Fatal(err)
	}
	found, err := s.FindByIdentity(ctx, wildFrontierPressing.Source, wildFrontierPressing.ExternalID)
	if err != nil {
		t.Fatal(err)
	}
	if found != albumID {
		t.Errorf("pressing on item %d, want %d", found, albumID)
	}
	requireItemGone(t, s, pressingID)
}

func TestMatchOntoKeepsTwoWrittenItemsApartAsAnOverlap(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	albumID, _ := knowSpotifyWildFrontier(t, s)
	pressingID := knowWildFrontierPressing(t, s)
	for _, itemID := range []int64{albumID, pressingID} {
		if err := s.Place(ctx, itemID, "s", store.AtBottom); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.MatchOnto(ctx, wildFrontierPressing, albumID); err != nil {
		t.Fatal(err)
	}
	requireItemKept(t, s, albumID)
	requireItemKept(t, s, pressingID)
	found, err := s.FindByIdentity(ctx, wildFrontierPressing.Source, wildFrontierPressing.ExternalID)
	if err != nil {
		t.Fatal(err)
	}
	if found != pressingID {
		t.Errorf("pressing on item %d, want %d", found, pressingID)
	}
}

func TestMatchOntoFoldsADiscogsOnlyArtistIntoTheSpotifyArtist(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	_, artistID := knowSpotifyWildFrontier(t, s)
	garyMooreOnDiscogs := record.Identity{Source: record.SourceDiscogsArtist, ExternalID: "3"}
	discogsArtistID, err := knowItem(ctx, s, garyMooreOnDiscogs, reading.DiscogsArtist{ID: 3, Name: "Gary Moore (2)"})
	if err != nil {
		t.Fatal(err)
	}
	if discogsArtistID == artistID {
		t.Fatalf("discogs artist already on the spotify artist")
	}
	if err := s.MatchOnto(ctx, garyMooreOnDiscogs, artistID); err != nil {
		t.Fatal(err)
	}
	found, err := s.FindByIdentity(ctx, garyMooreOnDiscogs.Source, garyMooreOnDiscogs.ExternalID)
	if err != nil {
		t.Fatal(err)
	}
	if found != artistID {
		t.Errorf("discogs artist on item %d, want %d", found, artistID)
	}
	requireItemGone(t, s, discogsArtistID)
}

func TestKnownOfKindReadsTitleAndMainArtist(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	albumID, artistID := knowSpotifyWildFrontier(t, s)
	knowWildFrontierPressing(t, s)
	albums, err := s.KnownOfKind(ctx, kind.Album, record.SourceSpotifyAlbum)
	if err != nil {
		t.Fatal(err)
	}
	if want := []store.Known{{ItemID: albumID, Title: "Wild Frontier", By: "Gary Moore", AlbumType: kind.AlbumTypeAlbum}}; !slices.Equal(albums, want) {
		t.Errorf("albums = %+v, want %+v", albums, want)
	}
	artists, err := s.KnownOfKind(ctx, kind.Artist, record.SourceSpotifyArtist)
	if err != nil {
		t.Fatal(err)
	}
	if want := []store.Known{{ItemID: artistID, Title: "Gary Moore"}}; !slices.Equal(artists, want) {
		t.Errorf("artists = %+v, want %+v", artists, want)
	}
}

func TestRecordedClaimsReadsEveryClaimOfOneSource(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	knowSpotifyWildFrontier(t, s)
	knowWildFrontierPressing(t, s)
	recorded, err := s.RecordedClaims(ctx, record.SourceDiscogsRelease)
	if err != nil {
		t.Fatal(err)
	}
	var pressing reading.DiscogsRelease
	if len(recorded) != 1 {
		t.Fatalf("recorded = %v", recorded)
	}
	if err := json.Unmarshal(recorded[wildFrontierPressing.ExternalID], &pressing); err != nil || pressing.Title != "Wild Frontier" {
		t.Errorf("pressing = %+v, %v", pressing, err)
	}
}
