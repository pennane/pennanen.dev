package discogs_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/platform/db"
	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/rule"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/discogs"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/syncs"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/take"
	"github.com/pennane/pennanen.dev/apps/log/internal/world"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

const wildFrontierCover = "https://i.discogs.com/wild-frontier.jpg"

type fakeCollection struct {
	copies            []discogs.Copy
	masterRequests    int
	nameVariations    map[int64][]string
	variationRequests int
	goneArtists       map[int64]struct{}
}

func (f *fakeCollection) NameVariations(_ context.Context, artistID int64) ([]string, error) {
	f.variationRequests++
	if _, gone := f.goneArtists[artistID]; gone {
		return nil, fmt.Errorf("artist %d: %w", artistID, discogs.ErrNotFound)
	}
	return f.nameVariations[artistID], nil
}

func (f *fakeCollection) Collection(context.Context) ([]discogs.Copy, error) {
	return f.copies, nil
}

func (f *fakeCollection) OriginalYear(_ context.Context, masterID int64) (int, error) {
	f.masterRequests++
	return 1987, nil
}

type harness struct {
	store      *store.Store
	collection *fakeCollection
	sync       *syncs.Sync
	changes    int
}

func newHarness(t *testing.T, copies ...discogs.Copy) *harness {
	t.Helper()
	ctx := context.Background()
	d, err := db.Open(ctx, filepath.Join(t.TempDir(), "log.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if err := take.WriteKindStatuses(ctx, d, kind.All()); err != nil {
		t.Fatal(err)
	}
	records := record.New(d, reading.ReadRecord, reading.ReadersVersion)
	h := &harness{
		store:      store.New(d, records, world.New(d, records), []rule.Proposer{discogs.Proposer}),
		collection: &fakeCollection{copies: copies},
	}
	syncer := &discogs.Syncer{Store: h.store, Collection: h.collection}
	h.sync, err = syncs.New(ctx, discogs.SyncName, record.SourceDiscogs, syncer.Work, h.store, func() { h.changes++ })
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func (h *harness) run(t *testing.T) syncs.Report {
	t.Helper()
	report := h.sync.Run(context.Background())
	if report.State != syncs.Succeeded || len(report.Problems) != 0 {
		t.Fatalf("sync: %+v", report)
	}
	return report
}

func (h *harness) itemOf(t *testing.T, id record.Identity) int64 {
	t.Helper()
	itemID, err := h.store.FindByIdentity(context.Background(), id.Source, id.ExternalID)
	if err != nil {
		t.Fatalf("%s: %v", id, err)
	}
	return itemID
}

func (h *harness) knowSpotifyWildFrontier(t *testing.T) int64 {
	t.Helper()
	ctx := context.Background()
	artist := record.Identity{Source: record.SourceSpotifyArtist, ExternalID: "gm"}
	if err := h.store.PutClaim(ctx, artist, map[string]any{"id": "gm", "name": "Gary Moore"}); err != nil {
		t.Fatal(err)
	}
	album := record.Identity{Source: record.SourceSpotifyAlbum, ExternalID: "wf"}
	if err := h.store.PutClaim(ctx, album, map[string]any{
		"id": "wf", "name": "Wild Frontier", "album_type": "album",
		"artists": []map[string]string{{"id": "gm", "name": "Gary Moore"}},
	}); err != nil {
		t.Fatal(err)
	}
	return h.itemOf(t, album)
}

func wildFrontierCopy(instanceID int64) discogs.Copy {
	return discogs.Copy{
		InstanceID: instanceID,
		DateAdded:  "2026-12-01T10:00:00-08:00",
		Folder:     "Rock",
		Release: reading.DiscogsRelease{
			ID: 21, MasterID: 7, Title: "Wild Frontier", Year: 2013, CoverURL: wildFrontierCover,
			Artists: []reading.DiscogsCredit{{ID: 3, Name: "Gary Moore (2)"}},
			Formats: []reading.DiscogsFormat{{Name: "Vinyl", Quantity: "1", Descriptions: []string{"LP", "Album"}}},
		},
	}
}

func releaseIdentity(id int64) record.Identity {
	return record.Identity{Source: record.SourceDiscogsRelease, ExternalID: strconv.FormatInt(id, 10)}
}

func takeIdentity(instanceID int64) record.Identity {
	return record.Identity{Source: record.SourceDiscogsTake, ExternalID: strconv.FormatInt(instanceID, 10)}
}

func TestACopyOfAKnownAlbumLandsOnIt(t *testing.T) {
	h := newHarness(t, wildFrontierCopy(100))
	albumID := h.knowSpotifyWildFrontier(t)
	report := h.run(t)
	if report.Counts[discogs.CountMatched] != 2 || report.Counts[discogs.CountCopiesAdded] != 1 || report.Counts[discogs.CountCopiesSeen] != 1 {
		t.Errorf("counts: %+v", report.Counts)
	}
	if got := h.itemOf(t, releaseIdentity(21)); got != albumID {
		t.Errorf("release on item %d, want %d", got, albumID)
	}
	if got := h.itemOf(t, takeIdentity(100)); got != albumID {
		t.Errorf("take on item %d, want %d", got, albumID)
	}
	artistOnDiscogs := h.itemOf(t, record.Identity{Source: record.SourceDiscogsArtist, ExternalID: "3"})
	if got := h.itemOf(t, record.Identity{Source: record.SourceSpotifyArtist, ExternalID: "gm"}); got != artistOnDiscogs {
		t.Errorf("discogs artist on item %d, spotify artist on %d", artistOnDiscogs, got)
	}
}

func TestAnUnknownRecordBecomesADiscogsOnlyAlbum(t *testing.T) {
	h := newHarness(t, wildFrontierCopy(100))
	h.run(t)
	album, err := h.store.GetItem(context.Background(), h.itemOf(t, releaseIdentity(21)))
	if err != nil {
		t.Fatal(err)
	}
	if album.Kind != kind.Album || album.Verdicts.Values["title"] != "Wild Frontier" || album.Verdicts.Values["cover"] != wildFrontierCover || album.Verdicts.Values["released"] != "1987" {
		t.Errorf("album: %s %v", album.Kind, album.Verdicts.Values)
	}
	artistID := h.itemOf(t, record.Identity{Source: record.SourceDiscogsArtist, ExternalID: "3"})
	if !hasRelation(album, kind.LinkBy, artistID) {
		t.Errorf("album relations %+v lack by → %d", album.Relations, artistID)
	}
	if _, err := h.store.ClaimOf(context.Background(), record.Identity{Source: record.SourceDiscogsArtist, ExternalID: "3"}, record.SourceSpotifyArtist); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("the discogs-only artist holds a spotify claim: %v", err)
	}
}

func hasRelation(v store.ItemView, linkType string, to int64) bool {
	for _, r := range v.Relations {
		if r.Type == linkType && r.ToID == to {
			return true
		}
	}
	return false
}

func TestTwoCopiesOfOneReleaseAreTwoTakes(t *testing.T) {
	h := newHarness(t, wildFrontierCopy(100), wildFrontierCopy(101))
	report := h.run(t)
	if report.Counts[discogs.CountCopiesAdded] != 2 {
		t.Errorf("counts: %+v", report.Counts)
	}
	albumID := h.itemOf(t, releaseIdentity(21))
	for _, instanceID := range []int64{100, 101} {
		if got := h.itemOf(t, takeIdentity(instanceID)); got != albumID {
			t.Errorf("take %d on item %d, want %d", instanceID, got, albumID)
		}
	}
	if h.collection.masterRequests != 1 {
		t.Errorf("one release fetched its master %d times", h.collection.masterRequests)
	}
}

func TestAGoneCopyIsRemoved(t *testing.T) {
	h := newHarness(t, wildFrontierCopy(100), wildFrontierCopy(101))
	h.run(t)
	h.collection.copies = []discogs.Copy{wildFrontierCopy(101)}
	report := h.run(t)
	if report.Counts[discogs.CountCopiesGone] != 1 {
		t.Errorf("counts: %+v", report.Counts)
	}
	ctx := context.Background()
	if _, err := h.store.FindByIdentity(ctx, record.SourceDiscogsTake, "100"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("the gone copy's take stays: %v", err)
	}
	h.itemOf(t, takeIdentity(101))
	h.itemOf(t, releaseIdentity(21))
}

func TestAnEmptyCollectionRemovesNothing(t *testing.T) {
	h := newHarness(t, wildFrontierCopy(100))
	h.run(t)
	h.collection.copies = nil
	report := h.sync.Run(context.Background())
	if report.State != syncs.Failed {
		t.Errorf("an empty collection over recorded copies: %+v", report)
	}
	h.itemOf(t, takeIdentity(100))
}

func TestASyncThatChangesNothingChangesNoData(t *testing.T) {
	h := newHarness(t, wildFrontierCopy(100))
	h.run(t)
	if h.changes != 1 {
		t.Fatalf("first run changed data %d times", h.changes)
	}
	masters := h.collection.masterRequests
	report := h.run(t)
	if h.changes != 1 {
		t.Errorf("an identical run changed data: %+v", report)
	}
	if h.collection.masterRequests != masters {
		t.Errorf("an identical run asked for masters %d→%d", masters, h.collection.masterRequests)
	}
}

func TestALaterSpotifyAlbumAbsorbsTheDiscogsOnlyAlbum(t *testing.T) {
	h := newHarness(t, wildFrontierCopy(100))
	h.run(t)
	albumID := h.knowSpotifyWildFrontier(t)
	report := h.run(t)
	if report.Counts[discogs.CountMatched] != 2 {
		t.Errorf("counts: %+v", report.Counts)
	}
	if got := h.itemOf(t, releaseIdentity(21)); got != h.itemOf(t, record.Identity{Source: record.SourceSpotifyAlbum, ExternalID: "wf"}) {
		t.Errorf("release on item %d, spotify album on %d", got, albumID)
	}
	if got := h.itemOf(t, takeIdentity(100)); got != h.itemOf(t, releaseIdentity(21)) {
		t.Errorf("take on item %d, release elsewhere", got)
	}
}

func TestAnArtistsNameVariationsAreLookedUpOnce(t *testing.T) {
	h := newHarness(t, wildFrontierCopy(100))
	h.collection.nameVariations = map[int64][]string{3: {"G. Moore"}}
	h.run(t)
	h.run(t)
	if h.collection.variationRequests != 1 {
		t.Errorf("variation requests = %d, want 1", h.collection.variationRequests)
	}
}

func TestARecordInAnotherScriptLandsOnItsAlbum(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t, discogs.Copy{
		InstanceID: 200, DateAdded: "2026-12-01T10:00:00-08:00",
		Release: reading.DiscogsRelease{
			ID: 6940610, Title: "Funky Stuff = ファンキー・スタッフ",
			Artists: []reading.DiscogsCredit{{ID: 3046567, Name: "Jiro Inagaki & Soul Media"}},
			Formats: []reading.DiscogsFormat{{Name: "Vinyl", Quantity: "1", Descriptions: []string{"LP", "Album"}}},
		},
	})
	h.collection.nameVariations = map[int64][]string{3046567: {"稲垣次郎とソウル・メディア"}}
	artist := record.Identity{Source: record.SourceSpotifyArtist, ExternalID: "ji"}
	if err := h.store.PutClaim(ctx, artist, map[string]any{"id": "ji", "name": "稲垣次郎とソウル・メディア"}); err != nil {
		t.Fatal(err)
	}
	album := record.Identity{Source: record.SourceSpotifyAlbum, ExternalID: "fs"}
	if err := h.store.PutClaim(ctx, album, map[string]any{
		"id": "fs", "name": "ファンキー・スタッフ", "album_type": "album",
		"artists": []map[string]string{{"id": "ji", "name": "稲垣次郎とソウル・メディア"}},
	}); err != nil {
		t.Fatal(err)
	}
	h.run(t)
	if got, want := h.itemOf(t, releaseIdentity(6940610)), h.itemOf(t, album); got != want {
		t.Errorf("release on item %d, want %d", got, want)
	}
	if got, want := h.itemOf(t, record.Identity{Source: record.SourceDiscogsArtist, ExternalID: "3046567"}), h.itemOf(t, artist); got != want {
		t.Errorf("discogs artist on item %d, want %d", got, want)
	}
}

func TestAnArtistDiscogsDoesNotKnowIsNotLookedUpAgain(t *testing.T) {
	h := newHarness(t, wildFrontierCopy(100))
	h.collection.goneArtists = map[int64]struct{}{3: {}}
	h.run(t)
	h.run(t)
	if h.collection.variationRequests != 1 {
		t.Errorf("variation requests = %d, want 1", h.collection.variationRequests)
	}
}

func TestASleeveMovesWithTheDiscogsOnlyAlbumIntoTheSpotifyAlbum(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t, wildFrontierCopy(100))
	h.run(t)
	discogsOnly := h.itemOf(t, releaseIdentity(21))
	front := store.SleevePhoto{Original: "front.jpg", Display: "front-800.jpg"}
	if err := h.store.SetSleevePhoto(ctx, discogsOnly, store.SleeveFront, front); err != nil {
		t.Fatal(err)
	}
	spotifyAlbum := h.knowSpotifyWildFrontier(t)
	if spotifyAlbum == discogsOnly {
		t.Fatal("the spotify album should start as its own item")
	}
	h.run(t)
	folded := h.itemOf(t, record.Identity{Source: record.SourceSpotifyAlbum, ExternalID: "wf"})
	if h.itemOf(t, releaseIdentity(21)) != folded {
		t.Fatal("the release did not fold into the spotify album")
	}
	view, err := h.store.GetItem(ctx, folded)
	if err != nil {
		t.Fatal(err)
	}
	if view.Sleeve == nil || *view.Sleeve.Front != front {
		t.Errorf("sleeve after the fold = %+v", view.Sleeve)
	}
}
