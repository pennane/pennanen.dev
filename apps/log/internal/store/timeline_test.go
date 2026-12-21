package store_test

import (
	"slices"
	"testing"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/timeline"
)

type listenedTimeline struct {
	*listing
	listened heardPlays
	prepared int
}

func newListenedTimeline(t *testing.T) *listenedTimeline {
	l := &listenedTimeline{listened: heardPlays{byKind: map[string]timeline.Listening{}}}
	l.listing = newListingWith(t, func() heardPlays {
		l.prepared++
		return l.listened
	})
	return l
}

func (l *listenedTimeline) play(kindName string, itemID int64, count int) {
	at := time.Now().UTC().Add(-time.Hour)
	for range count {
		listening := l.listened.byKind[kindName]
		listening.Plays = append(listening.Plays, timeline.Play{Tally: itemID, At: at, Plays: 1})
		listening.Scores = timeline.TalliedByItem
		l.listened.byKind[kindName] = listening
		l.listened.every = append(l.listened.every, at)
	}
}

func (l *listenedTimeline) timelineOf(kindName string) *store.KindTimeline {
	l.t.Helper()
	if err := l.s.ProposeAll(l.ctx); err != nil {
		l.t.Fatal(err)
	}
	got, err := l.s.Timeline(l.ctx, kindName)
	if err != nil {
		l.t.Fatal(err)
	}
	if got == nil {
		l.t.Fatalf("%s has no timeline", kindName)
	}
	return got
}

func lastTop(tl *store.KindTimeline) []int64 {
	last := tl.Months[len(tl.Months)-1]
	ids := []int64{}
	for _, s := range last.Top {
		ids = append(ids, s.ItemID)
	}
	return ids
}

func ranksAnywhere(tl *store.KindTimeline, itemID int64) bool {
	for _, m := range tl.Months {
		if slices.ContainsFunc(m.Top, func(s timeline.Standing) bool { return s.ItemID == itemID }) {
			return true
		}
	}
	for _, y := range tl.Years {
		if slices.ContainsFunc(y.Top, func(s timeline.Standing) bool { return s.ItemID == itemID }) {
			return true
		}
	}
	return false
}

func TestTimelineRanksOnlyItemsEveryShows(t *testing.T) {
	l := newListenedTimeline(t)
	hidden := l.artist("hidden", 10000)
	shown := l.artist("shown", 10000)
	private := store.Private
	if err := l.s.ChangeEntry(l.ctx, hidden, store.EntryChange{Visibility: &private}); err != nil {
		t.Fatal(err)
	}
	l.play(kind.Artist, hidden, 40)
	l.play(kind.Artist, shown, 30)

	got := l.timelineOf(kind.Artist)

	if ranksAnywhere(got, hidden) {
		t.Errorf("the hidden artist ranks: %+v", got.Months)
	}
	if _, named := got.Items[hidden]; named {
		t.Errorf("the hidden artist is in the items: %+v", got.Items)
	}
	if top := lastTop(got); len(top) == 0 || top[0] != shown {
		t.Errorf("top = %v, want the shown artist first", top)
	}
}

func TestTimelineRanksOnlyHeardThroughAlbums(t *testing.T) {
	l := newListenedTimeline(t)
	through := l.album("through", "album", 800, 2000)
	short := l.album("short", "album", 799, 2000)
	single := l.album("single", "single", 1000, 2000)
	l.play(kind.Album, through, 10)
	l.play(kind.Album, short, 20)
	l.play(kind.Album, single, 30)

	if got := lastTop(l.timelineOf(kind.Album)); !slices.Equal(got, []int64{through}) {
		t.Errorf("top = %v, want only %d", got, through)
	}
}

func TestTimelineItemsCarryTitleSlugAndPeak(t *testing.T) {
	l := newListenedTimeline(t)
	artist := l.artist("Massive Attack", 10000)
	l.play(kind.Artist, artist, 30)

	got := l.timelineOf(kind.Artist)
	item, named := got.Items[artist]
	if !named {
		t.Fatalf("items = %+v, want the artist", got.Items)
	}
	if item.Title != "Massive Attack" || item.Slug != "massive-attack" {
		t.Errorf("item = %+v, want Massive Attack at massive-attack", item)
	}
	if item.Peak == "" || item.Peak != got.Peaks[artist] {
		t.Errorf("peak = %q, want %q", item.Peak, got.Peaks[artist])
	}
}

func TestTimelineIsNilForKindsWithoutListening(t *testing.T) {
	l := newListenedTimeline(t)
	got, err := l.s.Timeline(l.ctx, kind.Movie)
	if err != nil || got != nil {
		t.Errorf("movie timeline = %+v %v, want nil", got, err)
	}
}

func TestTimelineRanksWithTheEligibilityOfTheRead(t *testing.T) {
	l := newListenedTimeline(t)
	top := l.artist("top", 10000)
	next := l.artist("next", 10000)
	l.play(kind.Artist, top, 40)
	l.play(kind.Artist, next, 30)
	if first := lastTop(l.timelineOf(kind.Artist)); !slices.Equal(first, []int64{top, next}) {
		t.Fatalf("top = %v, want %v", first, []int64{top, next})
	}
	preparedBefore := l.prepared
	private := store.Private
	if err := l.s.ChangeEntry(l.ctx, top, store.EntryChange{Visibility: &private}); err != nil {
		t.Fatal(err)
	}

	got, err := l.s.Timeline(l.ctx, kind.Artist)
	if err != nil {
		t.Fatal(err)
	}

	if top := lastTop(got); !slices.Equal(top, []int64{next}) {
		t.Errorf("top = %v, want only %d", top, next)
	}
	if again := l.prepared - preparedBefore; again != 0 {
		t.Errorf("listening prepared %d more times for a read, want 0", again)
	}
}

func TestTimelineIsNilUntilScoresAreStored(t *testing.T) {
	l := newListenedTimeline(t)
	l.play(kind.Artist, l.artist("shown", 10000), 30)

	got, err := l.s.Timeline(l.ctx, kind.Artist)

	if err != nil || got != nil {
		t.Errorf("timeline before any pass = %+v %v, want nil", got, err)
	}
}
