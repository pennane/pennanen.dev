package store_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world"
)

var (
	frontPhoto      = store.SleevePhoto{Original: "f-original.jpg", Display: "f-display.jpg"}
	backPhoto       = store.SleevePhoto{Original: "b-original.jpg", Display: "b-display.jpg"}
	newerFrontPhoto = store.SleevePhoto{Original: "f2-original.jpg", Display: "f2-display.jpg"}
)

func knowDisraeliGears(t *testing.T, ctx context.Context, s *store.Store) int64 {
	t.Helper()
	albumID, err := knowItem(ctx, s, record.Identity{Source: record.SourceSpotifyAlbum, ExternalID: "dg"},
		map[string]any{"id": "dg", "name": "Disraeli Gears", "album_type": "album", "artists": []map[string]string{{"id": "cream", "name": "Cream"}}})
	if err != nil {
		t.Fatal(err)
	}
	return albumID
}

func sleeveOf(t *testing.T, ctx context.Context, s *store.Store, itemID int64) *store.Sleeve {
	t.Helper()
	v, err := s.GetItem(ctx, itemID)
	if err != nil {
		t.Fatal(err)
	}
	return v.Sleeve
}

func sleeveRecords(t *testing.T, d *sql.DB) int {
	t.Helper()
	var count int
	if err := d.QueryRow(`SELECT count(*) FROM record_claim WHERE source = 'ap' AND external_id LIKE 'sleeve/%'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func TestAnAlbumKeepsOneSleevePhotoPerSide(t *testing.T) {
	ctx := context.Background()
	s, d := openStoreProposing(t)
	albumID := knowDisraeliGears(t, ctx, s)
	if got := sleeveOf(t, ctx, s, albumID); got != nil {
		t.Fatalf("sleeve before any photo = %+v", got)
	}
	for _, set := range []struct {
		side  store.SleeveSide
		photo store.SleevePhoto
	}{{store.SleeveFront, frontPhoto}, {store.SleeveBack, backPhoto}, {store.SleeveFront, newerFrontPhoto}, {store.SleeveFront, newerFrontPhoto}} {
		if err := s.SetSleevePhoto(ctx, albumID, set.side, set.photo); err != nil {
			t.Fatal(err)
		}
	}
	got := sleeveOf(t, ctx, s, albumID)
	if got == nil || *got.Front != newerFrontPhoto || *got.Back != backPhoto {
		t.Fatalf("sleeve = %+v", got)
	}
	if n := sleeveRecords(t, d); n != 2 {
		t.Errorf("%d sleeve records, want one per side", n)
	}

	if err := s.RemoveSleevePhoto(ctx, albumID, store.SleeveBack); err != nil {
		t.Fatal(err)
	}
	if got := sleeveOf(t, ctx, s, albumID); got == nil || got.Back != nil || *got.Front != newerFrontPhoto {
		t.Fatalf("sleeve after removing the back = %+v", got)
	}
	if err := s.RemoveSleevePhoto(ctx, albumID, store.SleeveFront); err != nil {
		t.Fatal(err)
	}
	if got := sleeveOf(t, ctx, s, albumID); got != nil {
		t.Errorf("sleeve after removing both = %+v", got)
	}
}

func TestOnlyAnAlbumHasASleeve(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	artistID, err := knowItem(ctx, s, record.Identity{Source: record.SourceSpotifyArtist, ExternalID: "cream"}, map[string]any{"id": "cream", "name": "Cream"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetSleevePhoto(ctx, artistID, store.SleeveFront, frontPhoto); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("sleeve on an artist: %v", err)
	}
}

func TestASleeveSideIsFrontOrBack(t *testing.T) {
	for _, text := range []string{"front", "back"} {
		if _, err := store.ParseSleeveSide(text); err != nil {
			t.Errorf("%s: %v", text, err)
		}
	}
	if _, err := store.ParseSleeveSide("spine"); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("spine: %v", err)
	}
}

func TestASleeveSurvivesARebuild(t *testing.T) {
	ctx := context.Background()
	s, d := openStoreProposing(t)
	albumID := knowDisraeliGears(t, ctx, s)
	if err := s.SetSleevePhoto(ctx, albumID, store.SleeveFront, frontPhoto); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`DELETE FROM item_identity WHERE source = 'ap'`); err != nil {
		t.Fatal(err)
	}
	records := record.New(d, reading.ReadRecord, reading.ReadersVersion)
	if _, err := world.New(d, records).Rebuild(ctx); err != nil {
		t.Fatal(err)
	}
	if got := sleeveOf(t, ctx, s, albumID); got == nil || *got.Front != frontPhoto {
		t.Errorf("sleeve after a rebuild = %+v", got)
	}
}

func TestOwnedAlbumsCarryTheirReleases(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	if err := s.PutClaim(ctx, record.Identity{Source: record.SourceDiscogsRelease, ExternalID: "21"}, reading.DiscogsRelease{
		ID: 21, Title: "Gold / Greatest Hits", Artists: []reading.DiscogsCredit{{ID: 1, Name: "ABBA"}},
		Formats: []reading.DiscogsFormat{{Name: "Vinyl", Descriptions: []string{"LP"}}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutClaim(ctx, record.Identity{Source: record.SourceDiscogsTake, ExternalID: "100"}, reading.DiscogsTake{InstanceID: 100, ReleaseID: 21}); err != nil {
		t.Fatal(err)
	}
	owned, err := s.OwnedAlbums(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(owned) != 1 || len(owned[0].Releases) != 1 || owned[0].Releases[0].Title != "Gold / Greatest Hits" || owned[0].Releases[0].Artists[0] != "ABBA" {
		t.Errorf("owned = %+v", owned)
	}
}
