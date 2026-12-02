package store_test

import (
	"context"
	"slices"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/rule"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

type listing struct {
	t           *testing.T
	ctx         context.Context
	s           *store.Store
	plays       map[int64]int64
	backToBack  map[int64]int64
	partlyHeard []int64
}

func newListing(t *testing.T) *listing {
	l := &listing{t: t, ctx: context.Background(), plays: map[int64]int64{}, backToBack: map[int64]int64{}}
	l.s, _ = openStoreProposing(t, rule.Proposer{
		Source: measuringSource,
		Propose: func(context.Context, record.Queryer) ([]rule.Proposal, error) {
			return nil, nil
		},
		Measure: func(context.Context, record.Queryer) ([]rule.Measure, error) {
			measures := []rule.Measure{}
			for id, count := range l.plays {
				measures = append(measures, rule.Measure{ItemID: id, Field: kind.FieldPlays, Value: count})
			}
			for id, count := range l.backToBack {
				measures = append(measures, rule.Measure{ItemID: id, Field: kind.FieldBackToBackPlays, Value: count})
			}
			for _, id := range l.partlyHeard {
				measures = append(measures, rule.Measure{ItemID: id, Field: kind.FieldUnheardTracks, Value: 2})
			}
			return measures, nil
		},
	})
	return l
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

func (l *listing) album(name string, plays int64) int64 {
	l.t.Helper()
	albumID := l.item(record.Identity{Source: record.SourceSpotifyAlbum, ExternalID: name}, map[string]any{"id": name, "name": name})
	auto, listened := store.Auto, kind.Listened
	if err := l.s.ChangeEntry(l.ctx, albumID, store.EntryChange{Status: &listened, Visibility: &auto}); err != nil {
		l.t.Fatal(err)
	}
	l.plays[albumID] = plays
	return albumID
}

func (l *listing) partly(name string, plays int64) int64 {
	albumID := l.album(name, plays)
	l.partlyHeard = append(l.partlyHeard, albumID)
	return albumID
}

func (l *listing) titles(among store.Among) []string {
	l.t.Helper()
	if err := l.s.ProposeAll(l.ctx); err != nil {
		l.t.Fatal(err)
	}
	items, err := l.s.PublicItems(l.ctx, kind.Album, among, 10, 0)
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

func (l *listing) setFloor(plays int) {
	l.t.Helper()
	albumKind, _ := kind.Get(kind.Album)
	settings, err := l.s.KindSettings(l.ctx, albumKind)
	if err != nil {
		l.t.Fatal(err)
	}
	settings.ListedFromPlays = plays
	if _, err := l.s.SetKindSettings(l.ctx, albumKind, settings); err != nil {
		l.t.Fatal(err)
	}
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

func TestAPartlyHeardAlbumIsLeftOutOfTheList(t *testing.T) {
	l := newListing(t)
	l.album("through", 5)
	l.partly("halfway", 5)

	if got := l.titles(store.Listed); !slices.Equal(got, []string{"through"}) {
		t.Fatalf("listed = %v", got)
	}
	if count, err := l.s.CountPublic(l.ctx, kind.Album, store.Everything); err != nil || count != 2 {
		t.Fatalf("shown count %d %v", count, err)
	}
}

func TestAnAlbumApMadePublicIsListedWhateverTheRules(t *testing.T) {
	l := newListing(t)
	halfway := l.partly("halfway", 1)
	l.setFloor(3)
	if got := l.titles(store.Listed); len(got) != 0 {
		t.Fatalf("listed before = %v", got)
	}
	public := store.Public
	if err := l.s.ChangeEntry(l.ctx, halfway, store.EntryChange{Visibility: &public}); err != nil {
		t.Fatal(err)
	}

	if got := l.titles(store.Listed); !slices.Equal(got, []string{"halfway"}) {
		t.Fatalf("listed = %v", got)
	}
}

func TestAListLeavesOutWhatWasPlayedLessThanItsFloor(t *testing.T) {
	l := newListing(t)
	l.album("often", 5)
	l.album("once", 1)
	l.setFloor(3)

	if got := l.titles(store.Listed); !slices.Equal(got, []string{"often"}) {
		t.Fatalf("listed = %v", got)
	}
	if count, err := l.s.CountPublic(l.ctx, kind.Album, store.Listed); err != nil || count != 1 {
		t.Fatalf("listed count %d %v", count, err)
	}
	movieKind, _ := kind.Get(kind.Movie)
	movies, err := l.s.KindSettings(l.ctx, movieKind)
	if err != nil {
		t.Fatal(err)
	}
	movies.ListedFromPlays = 3
	if _, err := l.s.SetKindSettings(l.ctx, movieKind, movies); err == nil {
		t.Fatal("a kind without plays took a plays floor")
	}
}

func TestWhatApScoredIsListedWhateverTheRules(t *testing.T) {
	l := newListing(t)
	l.score(l.partly("halfway", 1))
	l.setFloor(3)

	if got := l.titles(store.Listed); !slices.Equal(got, []string{"halfway"}) {
		t.Fatalf("listed = %v", got)
	}
}

func TestTiersHoldWhatApScoredWhenNoAxisIsRead(t *testing.T) {
	l := newListing(t)
	l.score(l.album("scored", 1))
	l.album("through", 5)

	if got := l.titles(store.Tiered); !slices.Equal(got, []string{"scored"}) {
		t.Fatalf("tiered = %v", got)
	}
}

func TestEveryListingHoldsWhatTheListLeavesOut(t *testing.T) {
	l := newListing(t)
	l.album("through", 5)
	halfway := l.partly("halfway", 5)

	if got := l.titles(store.Everything); !slices.Equal(got, []string{"halfway", "through"}) {
		t.Fatalf("every = %v", got)
	}
	listed, err := l.s.PublicIDs(l.ctx, kind.Album, store.Everything.OnlyListed(), 10)
	if err != nil {
		t.Fatal(err)
	}
	if _, on := listed[halfway]; on || len(listed) != 1 {
		t.Fatalf("listed ids = %v", listed)
	}
}

func TestAListCanCountBackToBackPlaysForItsFloor(t *testing.T) {
	l := newListing(t)
	l.backToBack[l.album("whole", 5)] = 3
	l.backToBack[l.album("shuffled", 9)] = 1
	albumKind, _ := kind.Get(kind.Album)
	settings, err := l.s.KindSettings(l.ctx, albumKind)
	if err != nil {
		t.Fatal(err)
	}
	settings.ListedFromPlays, settings.ListedPlaysCounted = 2, kind.FieldBackToBackPlays
	if _, err := l.s.SetKindSettings(l.ctx, albumKind, settings); err != nil {
		t.Fatal(err)
	}

	if got := l.titles(store.Listed); !slices.Equal(got, []string{"whole"}) {
		t.Fatalf("listed = %v", got)
	}
	settings.ListedPlaysCounted = kind.FieldTitle
	if _, err := l.s.SetKindSettings(l.ctx, albumKind, settings); err == nil {
		t.Fatal("a list counted titles as plays")
	}
}

func TestAListingFollowsWhatChangedSinceItWasLastRead(t *testing.T) {
	l := newListing(t)
	l.album("first", 5)
	if got := l.titles(store.Everything); !slices.Equal(got, []string{"first"}) {
		t.Fatalf("before = %v", got)
	}

	l.album("second", 5)

	if got := l.titles(store.Everything); !slices.Equal(got, []string{"first", "second"}) {
		t.Fatalf("after = %v", got)
	}
	if count, err := l.s.CountPublic(l.ctx, kind.Album, store.Everything); err != nil || count != 2 {
		t.Fatalf("count after %d %v", count, err)
	}
}
