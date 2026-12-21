package store_test

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/rule"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/timeline"
)

type listing struct {
	t             *testing.T
	ctx           context.Context
	s             *store.Store
	d             *sql.DB
	plays         map[int64]int64
	heardShare    map[int64]int64
	listens       map[int64]int64
	recentListens map[int64]int64
	copies        map[int64]int64
}

func newListing(t *testing.T) *listing {
	return newListingWith(t, func() heardPlays { return heardPlays{} })
}

type heardPlays struct {
	byKind map[string]timeline.Listening
	every  []time.Time
}

func (h heardPlays) scored(ctx context.Context, w rule.Weighing) (rule.TimelineScores, error) {
	scoring, err := w.TimelineScoring(ctx, h.every)
	if err != nil {
		return nil, err
	}
	for kindName, listening := range h.byKind {
		scoring.Score(kindName, func() timeline.Listening { return listening })
	}
	return scoring.Scored(), nil
}

func newListingWith(t *testing.T, listened func() heardPlays) *listing {
	l := &listing{t: t, ctx: context.Background(), plays: map[int64]int64{}, heardShare: map[int64]int64{}, listens: map[int64]int64{}, recentListens: map[int64]int64{}, copies: map[int64]int64{}}
	l.s, l.d = openStoreProposing(t, rule.Proposer{
		Source: measuringSource,
		Propose: func(context.Context, record.Queryer) ([]rule.Proposal, error) {
			return nil, nil
		},
		Prepare: func(ctx context.Context, _ record.Queryer, w rule.Weighing) (rule.Prepared, error) {
			timelines, err := listened().scored(ctx, w)
			return rule.Prepared{Measures: l.measures(), Timelines: timelines}, err
		},
	})
	return l
}

func (l *listing) measures() []rule.Measure {
	measures := []rule.Measure{}
	for field, values := range map[string]map[int64]int64{
		kind.FieldPlays:         l.plays,
		kind.FieldHeardShare:    l.heardShare,
		kind.FieldListens:       l.listens,
		kind.FieldRecentListens: l.recentListens,
		kind.FieldCopies:        l.copies,
	} {
		for id, value := range values {
			measures = append(measures, rule.Measure{ItemID: id, Field: field, Value: value})
		}
	}
	return measures
}

func (l *listing) item(id record.Identity, claim map[string]any) int64 {
	l.t.Helper()
	if err := l.s.PutClaim(l.ctx, id, claim); err != nil {
		l.t.Fatal(err)
	}
	itemID, err := l.s.FindByIdentity(l.ctx, id.Source, id.ExternalID)
	if err != nil {
		l.t.Fatal(err)
	}
	return itemID
}

func (l *listing) shown(id record.Identity, status string) int64 {
	l.t.Helper()
	itemID := l.item(id, map[string]any{"id": id.ExternalID, "name": id.ExternalID})
	auto := store.Auto
	if err := l.s.ChangeEntry(l.ctx, itemID, store.EntryChange{Status: &status, Visibility: &auto}); err != nil {
		l.t.Fatal(err)
	}
	return itemID
}

func (l *listing) album(name, albumType string, heardShare, listens int64) int64 {
	l.t.Helper()
	albumID := l.item(record.Identity{Source: record.SourceSpotifyAlbum, ExternalID: name}, map[string]any{"id": name, "name": name, "album_type": albumType})
	auto, listened := store.Auto, kind.Listened
	if err := l.s.ChangeEntry(l.ctx, albumID, store.EntryChange{Status: &listened, Visibility: &auto}); err != nil {
		l.t.Fatal(err)
	}
	l.heardShare[albumID], l.listens[albumID] = heardShare, listens
	return albumID
}

func (l *listing) artist(name string, listens int64) int64 {
	l.t.Helper()
	artistID := l.shown(record.Identity{Source: record.SourceSpotifyArtist, ExternalID: name}, kind.Listened)
	l.listens[artistID] = listens
	return artistID
}

func (l *listing) track(name string, plays int64) int64 {
	l.t.Helper()
	trackID := l.shown(record.Identity{Source: record.SourceSpotifyTrack, ExternalID: name}, kind.Listened)
	l.plays[trackID] = plays
	return trackID
}

func (l *listing) titles(among store.Among) []string {
	l.t.Helper()
	return l.titlesOf(kind.Album, among)
}

func (l *listing) titlesOf(kindName string, among store.Among) []string {
	l.t.Helper()
	if err := l.s.ProposeAll(l.ctx); err != nil {
		l.t.Fatal(err)
	}
	items, err := l.s.PublicItems(l.ctx, kindName, among, 10, 0)
	if err != nil {
		l.t.Fatal(err)
	}
	titles := []string{}
	for _, item := range items {
		titles = append(titles, item.Verdicts.Values[kind.FieldTitle].(string))
	}
	slices.Sort(titles)
	return titles
}

func (l *listing) setFloor(kindName string, plays int) error {
	l.t.Helper()
	k, _ := kind.Get(kindName)
	settings, err := l.s.KindSettings(l.ctx, k)
	if err != nil {
		l.t.Fatal(err)
	}
	settings.ListedFromPlays = plays
	_, err = l.s.SetKindSettings(l.ctx, k, settings)
	return err
}

func (l *listing) score(itemID int64) {
	l.t.Helper()
	axes, err := l.s.Axes(l.ctx)
	if err != nil {
		l.t.Fatal(err)
	}
	prestige, _ := axes.Find(kind.Prestige)
	division := prestige.Divisions[0].Key
	if err := l.s.ChangeEntry(l.ctx, itemID, store.EntryChange{Scores: map[string]*string{kind.Prestige: &division}}); err != nil {
		l.t.Fatal(err)
	}
}

func TestTiersHoldWhatApScoredWhenNoAxisIsRead(t *testing.T) {
	l := newListing(t)
	l.score(l.album("scored", "album", 1000, 2000))
	l.album("through", "album", 1000, 2000)

	if got := l.titles(store.Tiered); !slices.Equal(got, []string{"scored"}) {
		t.Fatalf("tiered = %v", got)
	}
}

func TestAListingFollowsWhatChangedSinceItWasLastRead(t *testing.T) {
	l := newListing(t)
	l.album("first", "album", 1000, 2000)
	if got := l.titles(store.Everything); !slices.Equal(got, []string{"first"}) {
		t.Fatalf("before = %v", got)
	}

	l.album("second", "album", 1000, 2000)

	if got := l.titles(store.Everything); !slices.Equal(got, []string{"first", "second"}) {
		t.Fatalf("after = %v", got)
	}
	if count, err := l.s.CountPublic(l.ctx, kind.Album, store.Everything); err != nil || count != 2 {
		t.Fatalf("count after %d %v", count, err)
	}
}

func TestASingleIsLeftOutOfTheAlbumList(t *testing.T) {
	l := newListing(t)
	l.album("single", "single", 1000, 10000)

	if got := l.titles(store.Listed); len(got) != 0 {
		t.Fatalf("listed = %v", got)
	}
	if got := l.titles(store.Everything); !slices.Equal(got, []string{"single"}) {
		t.Fatalf("every = %v", got)
	}
}

func TestAnAlbumHeardForEightyPercentIsListed(t *testing.T) {
	l := newListing(t)
	l.album("through", "album", 800, 2000)
	l.album("short", "album", 799, 2000)

	if got := l.titles(store.Listed); !slices.Equal(got, []string{"through"}) {
		t.Fatalf("listed = %v", got)
	}
	if count, err := l.s.CountPublic(l.ctx, kind.Album, store.Listed); err != nil || count != 1 {
		t.Fatalf("listed count %d %v", count, err)
	}
}

func TestAnAlbumOfNoiseIsLeftOut(t *testing.T) {
	l := newListing(t)
	l.album("noise", "album", 1000, 400)

	if got := l.titles(store.Listed); len(got) != 0 {
		t.Fatalf("listed = %v", got)
	}
}

func TestAnArtistAtTheLowestFloorIsListed(t *testing.T) {
	l := newListing(t)
	l.artist("floor", 5000)
	l.artist("under", 4999)

	if got := l.titlesOf(kind.Artist, store.Listed); !slices.Equal(got, []string{"floor"}) {
		t.Fatalf("listed = %v", got)
	}
}

func TestAnArtistHeardLatelyIsListedByTheRecentWindow(t *testing.T) {
	l := newListing(t)
	recent := l.artist("lately", 4000)
	l.recentListens[recent] = 3000
	l.recentListens[l.artist("barely", 4000)] = 2999

	if got := l.titlesOf(kind.Artist, store.Listed); !slices.Equal(got, []string{"lately"}) {
		t.Fatalf("listed = %v", got)
	}
}

func TestWhatApScoredOrMadePublicIsListedWhateverTheRules(t *testing.T) {
	l := newListing(t)
	l.score(l.album("scored", "single", 0, 0))
	noise := l.artist("public", 0)
	public := store.Public
	if err := l.s.ChangeEntry(l.ctx, noise, store.EntryChange{Visibility: &public}); err != nil {
		t.Fatal(err)
	}

	if got := l.titles(store.Listed); !slices.Equal(got, []string{"scored"}) {
		t.Fatalf("albums listed = %v", got)
	}
	if got := l.titlesOf(kind.Artist, store.Listed); !slices.Equal(got, []string{"public"}) {
		t.Fatalf("artists listed = %v", got)
	}
}

func TestTracksKeepListedFrom(t *testing.T) {
	l := newListing(t)
	l.track("often", 5)
	l.track("once", 1)
	if err := l.setFloor(kind.Track, 3); err != nil {
		t.Fatal(err)
	}

	if got := l.titlesOf(kind.Track, store.Listed); !slices.Equal(got, []string{"often"}) {
		t.Fatalf("listed = %v", got)
	}
	if err := l.setFloor(kind.Movie, 3); !errors.Is(err, store.ErrInvalid) {
		t.Fatalf("a kind without plays took a plays floor: %v", err)
	}
}

func TestAnAlbumsOldListedFromIsDroppedOnRead(t *testing.T) {
	l := newListing(t)
	if _, err := l.d.Exec(`INSERT INTO setting (key, value) VALUES ('kind:album', '{"title":"albums","listedFromPlays":1}')`); err != nil {
		t.Fatal(err)
	}
	albumKind, _ := kind.Get(kind.Album)
	settings, err := l.s.KindSettings(l.ctx, albumKind)
	if err != nil {
		t.Fatal(err)
	}
	if settings.ListedFromPlays != 0 {
		t.Fatalf("listed from = %d", settings.ListedFromPlays)
	}
	if _, err := l.s.SetKindSettings(l.ctx, albumKind, settings); err != nil {
		t.Fatalf("saving the read settings: %v", err)
	}
	if err := l.setFloor(kind.Album, 3); !errors.Is(err, store.ErrInvalid) {
		t.Fatalf("an album took a plays floor: %v", err)
	}
}

func TestEveryListingHoldsWhatTheListLeavesOut(t *testing.T) {
	l := newListing(t)
	l.album("through", "album", 1000, 2000)
	single := l.album("single", "single", 1000, 2000)

	if got := l.titles(store.Everything); !slices.Equal(got, []string{"single", "through"}) {
		t.Fatalf("every = %v", got)
	}
	listed, err := l.s.PublicIDs(l.ctx, kind.Album, store.Everything.OnlyListed(), 10)
	if err != nil {
		t.Fatal(err)
	}
	if _, on := listed[single]; on || len(listed) != 1 {
		t.Fatalf("listed ids = %v", listed)
	}
}

func TestAnArtistOnAFloorWithAFractionIsListedInTheBandItReads(t *testing.T) {
	l := newListing(t)
	l.artist("fraction", 16100)
	artistKind, _ := kind.Get(kind.Artist)
	settings, err := l.s.KindSettings(l.ctx, artistKind)
	if err != nil {
		t.Fatal(err)
	}
	floors := kind.BandFloors{1000, 1000, 1000, 1000, 16.1}
	settings.Listening.BandFloors = floors
	if _, err := l.s.SetKindSettings(l.ctx, artistKind, settings); err != nil {
		t.Fatal(err)
	}

	if band := floors.BandOf(kind.Listens{Total: float64(16100) / float64(kind.Thousandths)}); band != kind.Seldom {
		t.Fatalf("band = %v", band)
	}
	if got := l.titlesOf(kind.Artist, store.Listed); !slices.Equal(got, []string{"fraction"}) {
		t.Fatalf("listed = %v", got)
	}
}

func TestListeningStoredAsNullReadsTheDefaults(t *testing.T) {
	l := newListing(t)
	if _, err := l.d.Exec(`INSERT INTO setting (key, value) VALUES ('kind:artist', '{"title":"artists","listening":null}')`); err != nil {
		t.Fatal(err)
	}
	artistKind, _ := kind.Get(kind.Artist)
	settings, err := l.s.KindSettings(l.ctx, artistKind)
	if err != nil {
		t.Fatal(err)
	}
	if settings.Listening == nil || *settings.Listening != *artistKind.DefaultListening {
		t.Fatalf("listening = %+v", settings.Listening)
	}
}

func (l *listing) owned(kindName, name string, copies int64) int64 {
	l.t.Helper()
	source := record.SourceSpotifyAlbum
	if kindName == kind.Artist {
		source = record.SourceSpotifyArtist
	}
	itemID := l.item(record.Identity{Source: source, ExternalID: name}, map[string]any{"id": name, "name": name, "album_type": "single"})
	auto, untriaged := store.Auto, kind.Untriaged
	if err := l.s.ChangeEntry(l.ctx, itemID, store.EntryChange{Status: &untriaged, Visibility: &auto}); err != nil {
		l.t.Fatal(err)
	}
	l.copies[itemID] = copies
	return itemID
}

func TestAnOwnedAlbumNobodyHeardIsPublicAndListed(t *testing.T) {
	l := newListing(t)
	l.owned(kind.Album, "owned", 1)
	l.owned(kind.Album, "unowned", 0)

	if got := l.titles(store.Listed); !slices.Equal(got, []string{"owned"}) {
		t.Fatalf("listed = %v", got)
	}
	if got := l.titles(store.Everything); !slices.Equal(got, []string{"owned"}) {
		t.Fatalf("every = %v", got)
	}
}

func TestAnAlbumWithNoCopiesLeftIsNotPublic(t *testing.T) {
	l := newListing(t)
	albumID := l.owned(kind.Album, "gone", 1)
	if got := l.titles(store.Everything); !slices.Equal(got, []string{"gone"}) {
		t.Fatalf("owned = %v", got)
	}
	delete(l.copies, albumID)

	if got := l.titles(store.Everything); len(got) != 0 {
		t.Fatalf("every = %v", got)
	}
	if got := l.titles(store.Listed); len(got) != 0 {
		t.Fatalf("listed = %v", got)
	}
}

func TestAHiddenOwnedAlbumStaysHidden(t *testing.T) {
	l := newListing(t)
	albumID := l.owned(kind.Album, "hidden", 2)
	private := store.Private
	if err := l.s.ChangeEntry(l.ctx, albumID, store.EntryChange{Visibility: &private}); err != nil {
		t.Fatal(err)
	}

	if got := l.titles(store.Everything); len(got) != 0 {
		t.Fatalf("every = %v", got)
	}
}

func TestAnOwnedArtistIsPublic(t *testing.T) {
	l := newListing(t)
	l.owned(kind.Artist, "owned", 3)

	if got := l.titlesOf(kind.Artist, store.Listed); !slices.Equal(got, []string{"owned"}) {
		t.Fatalf("listed = %v", got)
	}
}

func TestPressingsHideTheCataloguingMonth(t *testing.T) {
	l := newListing(t)
	release := record.Identity{Source: record.SourceDiscogsRelease, ExternalID: "21"}
	if err := l.s.PutClaim(l.ctx, release, reading.DiscogsRelease{
		ID: 21, Title: "Wild Frontier", Year: 1987,
		Formats: []reading.DiscogsFormat{{Name: "Vinyl", Quantity: "1", Descriptions: []string{"LP", "Album"}}},
		Labels:  []reading.DiscogsLabel{{Name: "10 Records", CatalogueNumber: "DIX 56"}},
	}); err != nil {
		t.Fatal(err)
	}
	for _, take := range []reading.DiscogsTake{
		{InstanceID: 2, ReleaseID: 21, DateAdded: "2025-01-12T10:00:00-08:00", Folder: "Rock"},
		{InstanceID: 1, ReleaseID: 21, DateAdded: "2021-05-10T10:00:00-07:00"},
	} {
		id := record.Identity{Source: record.SourceDiscogsTake, ExternalID: strconv.FormatInt(take.InstanceID, 10)}
		if err := l.s.PutClaimAbout(l.ctx, id, release, take); err != nil {
			t.Fatal(err)
		}
	}
	itemID, err := l.s.FindByIdentity(l.ctx, release.Source, release.ExternalID)
	if err != nil {
		t.Fatal(err)
	}

	got, err := l.s.PressingsOf(l.ctx, itemID)
	if err != nil {
		t.Fatal(err)
	}
	link := "https://www.discogs.com/release/21"
	want := []store.Pressing{
		{Link: link, Format: "LP", Label: "10 Records", CatalogueNumber: "DIX 56", PressingYear: "1987"},
		{Link: link, Format: "LP", Label: "10 Records", CatalogueNumber: "DIX 56", PressingYear: "1987", InCollectionSince: "2025-01-12", Folder: "Rock"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("pressings = %+v, want %+v", got, want)
	}
}
