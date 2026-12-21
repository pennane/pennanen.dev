package spotify

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/platform/db"
	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/rule"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/timeline"
)

const (
	pendulum  int64 = 1
	daftPunk  int64 = 2
	discovery int64 = 3
	strangers int64 = 4
	homework  int64 = 5
	alive     int64 = 6
	aroundT   int64 = 7
	oneMoreT  int64 = 8
	veridisT  int64 = 9
)

func externalID(itemID int64) string {
	return fmt.Sprintf("x%d", itemID)
}

func knownItems() identities {
	known := identities{albums: map[string]int64{}, artists: map[string]int64{}, tracks: map[string]int64{}}
	for itemID := pendulum; itemID <= veridisT; itemID++ {
		known.albums[externalID(itemID)] = itemID
		known.artists[externalID(itemID)] = itemID
		known.tracks[externalID(itemID)] = itemID
	}
	return known
}

func logged(itemID int64, ruleName string) rule.Proposal {
	return rule.Proposal{ItemID: itemID, Rule: ruleName, Subject: rule.SubjectEntry, Value: rule.EntryLogged, Strength: rule.Applying}
}

func status(itemID int64, ruleName, value, at string) rule.Proposal {
	return rule.Proposal{ItemID: itemID, Rule: ruleName, Subject: rule.SubjectStatus, Value: value, Strength: rule.Applying, ChangedAt: at}
}

func assertProposals(t *testing.T, got, want []rule.Proposal) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("proposals = %+v\nwant %+v", got, want)
	}
}

func snapshotAt(n int) string {
	return time.Date(2026, 1, 1, 3, 0, 0, 0, time.UTC).AddDate(0, 0, n).Format(time.RFC3339)
}

func dayOf(n int) string {
	return snapshotAt(n)[:10]
}

type dailyListing struct {
	timeRange TimeRange
	n         int
	artists   []int64
}

func inTopArtists(itemID int64, timeRange TimeRange, n int) dailyListing {
	return dailyListing{timeRange: timeRange, n: n, artists: []int64{itemID}}
}

func listed(timeRange TimeRange, n int) dailyListing {
	return dailyListing{timeRange: timeRange, n: n}
}

func snapshots(itemID int64, from, through int) []dailyListing {
	var listings []dailyListing
	for n := from; n <= through; n++ {
		listings = append(listings, inTopArtists(itemID, ShortTerm, n))
	}
	return listings
}

type listedDay struct {
	timeRange TimeRange
	n         int
}

func storedOnChange(listings []dailyListing) records {
	byDay := map[listedDay][]string{}
	days := map[int]struct{}{}
	for _, l := range listings {
		day := listedDay{l.timeRange, l.n}
		for _, artist := range l.artists {
			byDay[day] = append(byDay[day], externalID(artist))
		}
		if _, seen := byDay[day]; !seen {
			byDay[day] = []string{}
		}
		days[l.n] = struct{}{}
	}
	r := records{items: knownItems()}
	written := map[TimeRange][]string{}
	for _, n := range slices.Sorted(maps.Keys(days)) {
		for _, timeRange := range TimeRanges {
			entries, listedThatDay := byDay[listedDay{timeRange, n}]
			if !listedThatDay {
				continue
			}
			if previous, has := written[timeRange]; has && slices.Equal(previous, entries) {
				continue
			}
			written[timeRange] = entries
			r.artistLists = append(r.artistLists, artistList(timeRange, n, entries...))
		}
		r.checked = append(r.checked, checkedDay{day: dayOf(n), at: snapshotAt(n)})
	}
	return r
}

func artistList(timeRange TimeRange, n int, artists ...string) topList[string] {
	entries := make([]*string, 0, len(artists))
	for _, artist := range artists {
		entries = append(entries, &artist)
	}
	return topList[string]{timeRange: timeRange, day: dayOf(n), at: snapshotAt(n), entries: entries}
}

func artistsList(timeRange TimeRange, n int, itemIDs ...int64) topList[string] {
	artists := make([]string, 0, len(itemIDs))
	for _, itemID := range itemIDs {
		artists = append(artists, externalID(itemID))
	}
	return artistList(timeRange, n, artists...)
}

func checkedDays(from, through int) []checkedDay {
	var checked []checkedDay
	for n := from; n <= through; n++ {
		checked = append(checked, checkedDay{day: dayOf(n), at: snapshotAt(n)})
	}
	return checked
}

func onAlbum(album int64) *topTrackEntry {
	return &topTrackEntry{Track: "track-on-" + externalID(album), Album: externalID(album)}
}

func theTrack(track, album int64) *topTrackEntry {
	return &topTrackEntry{Track: externalID(track), Album: externalID(album)}
}

func trackList(timeRange TimeRange, n int, entries ...*topTrackEntry) topList[topTrackEntry] {
	return topList[topTrackEntry]{timeRange: timeRange, day: dayOf(n), at: snapshotAt(n), entries: entries}
}

func deepTrackList(timeRange TimeRange, n, length int, at map[int]*topTrackEntry) topList[topTrackEntry] {
	entries := make([]*topTrackEntry, 0, length)
	for place := 1; place <= length; place++ {
		entry, placed := at[place]
		if !placed {
			entry = &topTrackEntry{Track: fmt.Sprintf("unknown-%d", place), Album: "unknown"}
		}
		entries = append(entries, entry)
	}
	return trackList(timeRange, n, entries...)
}

func playOf(track, album int64, at string) play {
	return play{track: externalID(track), album: externalID(album), at: at}
}

func playTitled(track, title string, album int64, at string) play {
	return play{track: track, album: externalID(album), title: title, at: at}
}

func wholeAlbum(albumID int64, titles ...string) edition {
	e := edition{albumID: albumID}
	for _, title := range titles {
		e.tracks = append(e.tracks, editionTrack{spotifyID: title, title: title, seconds: 200})
	}
	return e
}

const at1 = "2025-07-01T10:00:00Z"

func playsOfTitles(album int64, titles ...string) []play {
	var plays []play
	for _, title := range titles {
		plays = append(plays, playTitled(title, title, album, at1))
	}
	return plays
}

func heardOf(e edition, plays []play, marked []int64) wholeListening {
	return songTalliesOf([]edition{e}, records{plays: plays, items: knownItems()}, marked).wholeListening()[e.albumID]
}

func TestEightyPercentExactlyIsHeardThrough(t *testing.T) {
	e := wholeAlbum(discovery, "a", "b", "c", "d", "e")
	got := heardOf(e, playsOfTitles(discovery, "a", "b", "c", "d"), nil)
	if got != (wholeListening{unheard: 1, heardShare: 800, backToBack: 1}) {
		t.Fatalf("%+v", got)
	}
}

func TestLessThanEightyPercentHasNoBackToBackPlays(t *testing.T) {
	e := wholeAlbum(discovery, "a", "b", "c", "d", "e", "f", "g", "h", "i")
	got := heardOf(e, playsOfTitles(discovery, "a", "b", "c", "d", "e", "f", "g"), nil)
	if got != (wholeListening{unheard: 2, heardShare: 777, backToBack: 0}) {
		t.Fatalf("%+v", got)
	}
}

func TestAPlayUnderAnotherCopysTrackIDIsHeardByTitle(t *testing.T) {
	e := edition{albumID: discovery, tracks: []editionTrack{{spotifyID: "blue-rondo", title: "Blue Rondo à la Turk", seconds: 200}}}
	got := heardOf(e, []play{playTitled("other-copy", "BLUE RONDO À LA TURK", discovery, at1)}, nil)
	if got != (wholeListening{heardShare: 1000, backToBack: 1}) {
		t.Fatalf("%+v", got)
	}
}

func TestARelinkedPlayOnTheSameAlbumIsHeardNextToATitleTwin(t *testing.T) {
	e := edition{albumID: discovery, tracks: []editionTrack{
		{spotifyID: "intro", title: "Intro", seconds: 200}, {spotifyID: "intro-reprise", title: "Intro", seconds: 200},
	}}
	plays := []play{playTitled("intro-relinked", "Intro", discovery, at1), playTitled("intro", "Intro", discovery, at1)}
	got := heardOf(e, plays, nil)
	if got != (wholeListening{heardShare: 1000, backToBack: 1}) {
		t.Fatalf("%+v", got)
	}
}

func TestARemasteredTrackIsHeardOnTheOriginal(t *testing.T) {
	e := edition{albumID: discovery, tracks: []editionTrack{{spotifyID: "battery", title: "Battery", seconds: 200}}}
	got := heardOf(e, []play{playTitled("battery-remastered", "Battery - Remastered", discovery, at1)}, nil)
	if got != (wholeListening{heardShare: 1000, backToBack: 1}) {
		t.Fatalf("%+v", got)
	}
}

func TestAnAcousticVersionIsNotHeardAsTheOriginal(t *testing.T) {
	e := edition{albumID: discovery, tracks: []editionTrack{{spotifyID: "battery", title: "Battery", seconds: 200}}}
	got := heardOf(e, []play{playTitled("battery-acoustic", "Battery (Acoustic Version)", discovery, at1)}, nil)
	if got != (wholeListening{unheard: 1, heardShare: 0}) {
		t.Fatalf("%+v", got)
	}
}

func TestATitleOnAnotherAlbumIsNotHeard(t *testing.T) {
	e := edition{albumID: discovery, tracks: []editionTrack{{spotifyID: "blue-rondo", title: "Blue Rondo à la Turk", seconds: 200}}}
	got := heardOf(e, []play{playTitled("other-copy", "BLUE RONDO À LA TURK", homework, at1)}, nil)
	if got != (wholeListening{unheard: 1, heardShare: 0}) {
		t.Fatalf("%+v", got)
	}
}

func TestEveryPlayCountsOnceForItsTrack(t *testing.T) {
	e := wholeAlbum(discovery, "a")
	got := heardOf(e, playsOfTitles(discovery, "a", "a"), nil)
	if got.backToBack != 2 {
		t.Fatalf("%+v", got)
	}
}

func TestBackToBackPlaysAreTheFewestOfTheHeardTracks(t *testing.T) {
	e := wholeAlbum(discovery, "a", "b", "c", "d", "e")
	plays := playsOfTitles(discovery, "a", "a", "a", "b", "b", "b", "c", "c", "d", "d", "d")
	got := heardOf(e, plays, nil)
	if got != (wholeListening{unheard: 1, heardShare: 800, backToBack: 2}) {
		t.Fatalf("%+v", got)
	}
}

func TestATrackApMarkedListenedIsHeardButNotCounted(t *testing.T) {
	e := edition{albumID: discovery, tracks: []editionTrack{{spotifyID: externalID(aroundT), seconds: 200}, {spotifyID: externalID(veridisT), seconds: 200}}}
	got := heardOf(e, []play{playOf(aroundT, discovery, at1), playOf(aroundT, discovery, at1)}, []int64{veridisT})
	if got != (wholeListening{heardShare: 1000, backToBack: 2}) {
		t.Fatalf("%+v", got)
	}
}

func TestSavedAlbumIsWantedUntilHeard(t *testing.T) {
	got := propose(records{saves: []save{{discovery, "2025-05-01T10:00:00Z"}}, items: knownItems()}, nil, nil)
	assertProposals(t, got, []rule.Proposal{logged(discovery, RuleAlbum), status(discovery, RuleAlbum, kind.Want, "2025-05-01T10:00:00Z")})
}

func TestHeardAlbumIsListenedFromFirstHearing(t *testing.T) {
	got := propose(records{
		saves: []save{{discovery, "2025-05-01T10:00:00Z"}},
		plays: []play{playOf(aroundT, discovery, "2025-07-01T10:00:00.589Z"), playOf(aroundT, discovery, "2025-08-01T10:00:00Z")},
		trackLists: []topList[topTrackEntry]{{
			timeRange: ShortTerm, day: "2025-06-01", at: "2025-06-01T03:00:00Z", entries: []*topTrackEntry{nil, onAlbum(discovery)},
		}},
		items: knownItems(),
	}, nil, nil)
	assertProposals(t, got, []rule.Proposal{
		logged(discovery, RuleAlbum), status(discovery, RuleAlbum, kind.Listened, "2025-06-01T03:00:00Z"),
		logged(aroundT, RuleTrack), status(aroundT, RuleTrack, kind.Listened, "2025-07-01T10:00:00Z"),
	})

	unsaved := propose(records{plays: []play{playOf(aroundT, discovery, "2025-07-01T10:00:00.589Z")}, items: knownItems()}, nil, nil)
	assertProposals(t, unsaved, []rule.Proposal{
		status(discovery, RuleAlbum, kind.Listened, "2025-07-01T10:00:00Z"),
		logged(aroundT, RuleTrack), status(aroundT, RuleTrack, kind.Listened, "2025-07-01T10:00:00Z"),
	})
}

func TestArtistInEveryRecentSnapshotIsListeningSinceTheRunBegan(t *testing.T) {
	observed := append(snapshots(daftPunk, 1, 30), snapshots(pendulum, 21, 30)...)
	observed = append(observed, inTopArtists(pendulum, ShortTerm, 5))
	got := propose(storedOnChange(observed), nil, nil)
	listeningSince21st := status(pendulum, RuleArtist, kind.Listening, snapshotAt(21))
	assertProposals(t, got, []rule.Proposal{
		logged(pendulum, RuleArtist), listeningSince21st,
		logged(daftPunk, RuleArtist), status(daftPunk, RuleArtist, kind.Listening, snapshotAt(1)),
	})

	again := propose(storedOnChange(append(observed, inTopArtists(daftPunk, ShortTerm, 31), inTopArtists(pendulum, ShortTerm, 31))), nil, nil)
	assertProposals(t, again, got)
}

func TestArtistThatDroppedOutIsListenedFromTheNextSnapshot(t *testing.T) {
	observed := append(snapshots(daftPunk, 1, 8), snapshots(pendulum, 1, 5)...)
	observed = append(observed, inTopArtists(pendulum, LongTerm, 8))
	got := propose(storedOnChange(observed), nil, nil)
	assertProposals(t, got, []rule.Proposal{
		logged(pendulum, RuleArtist), status(pendulum, RuleArtist, kind.Listened, snapshotAt(6)),
		logged(daftPunk, RuleArtist), status(daftPunk, RuleArtist, kind.Listening, snapshotAt(1)),
	})
}

func TestArtistOnlyBehindASavedAlbumIsListenedFromTheSave(t *testing.T) {
	got := propose(records{
		saves: []save{{discovery, "2025-05-01T10:00:00Z"}, {discovery, "2026-02-01T03:00:00Z"}},
		items: knownItems(),
	}, []mainArtist{{albumID: discovery, artistID: daftPunk}}, nil)
	assertProposals(t, got, []rule.Proposal{
		logged(daftPunk, RuleArtist), status(daftPunk, RuleArtist, kind.Listened, "2025-05-01T10:00:00Z"),
		logged(discovery, RuleAlbum), status(discovery, RuleAlbum, kind.Want, "2025-05-01T10:00:00Z"),
	})
}

func TestArtistOnlyInLongerListsIsListenedFromItsFirstListing(t *testing.T) {
	observed := append(snapshots(daftPunk, 1, 3), inTopArtists(pendulum, MediumTerm, 2), inTopArtists(pendulum, LongTerm, 3))
	got := propose(storedOnChange(observed), nil, nil)
	assertProposals(t, got, []rule.Proposal{
		logged(pendulum, RuleArtist), status(pendulum, RuleArtist, kind.Listened, snapshotAt(2)),
		logged(daftPunk, RuleArtist), status(daftPunk, RuleArtist, kind.Listening, snapshotAt(1)),
	})
}

func TestStrangerArtistSaysNothing(t *testing.T) {
	got := propose(records{plays: []play{playOf(aroundT, discovery, "2025-07-01T10:00:00Z")}, items: knownItems()}, []mainArtist{{albumID: discovery, artistID: strangers}}, nil)
	assertProposals(t, got, []rule.Proposal{
		status(discovery, RuleAlbum, kind.Listened, "2025-07-01T10:00:00Z"),
		logged(aroundT, RuleTrack), status(aroundT, RuleTrack, kind.Listened, "2025-07-01T10:00:00Z"),
	})
}

func TestAnEmptyShortTermListingIsASnapshotTheArtistDroppedOutOf(t *testing.T) {
	observed := append(snapshots(pendulum, 1, 3), listed(ShortTerm, 1), listed(ShortTerm, 2), listed(ShortTerm, 3), listed(ShortTerm, 4), listed(LongTerm, 5))
	got := propose(storedOnChange(observed), nil, nil)
	assertProposals(t, got, []rule.Proposal{
		logged(pendulum, RuleArtist), status(pendulum, RuleArtist, kind.Listened, snapshotAt(4)),
	})
}

func TestArtistStatusFollowsTheShortTermListAcrossCheckedDays(t *testing.T) {
	droppedOut := propose(records{
		artistLists: []topList[string]{
			artistsList(ShortTerm, 1, daftPunk, pendulum),
			artistsList(LongTerm, 1, pendulum),
			artistsList(ShortTerm, 6, daftPunk),
		},
		checked: checkedDays(1, 8),
		items:   knownItems(),
	}, nil, nil)
	assertProposals(t, droppedOut, []rule.Proposal{
		logged(pendulum, RuleArtist), status(pendulum, RuleArtist, kind.Listened, snapshotAt(6)),
		logged(daftPunk, RuleArtist), status(daftPunk, RuleArtist, kind.Listening, snapshotAt(1)),
	})

	cameBack := propose(records{
		artistLists: []topList[string]{
			artistsList(ShortTerm, 1, daftPunk, pendulum),
			artistsList(ShortTerm, 4, daftPunk),
			artistsList(LongTerm, 10, daftPunk, pendulum),
			artistsList(ShortTerm, 21, pendulum, daftPunk),
		},
		checked: checkedDays(1, 30),
		items:   knownItems(),
	}, nil, nil)
	assertProposals(t, cameBack, []rule.Proposal{
		logged(pendulum, RuleArtist), status(pendulum, RuleArtist, kind.Listening, snapshotAt(21)),
		logged(daftPunk, RuleArtist), status(daftPunk, RuleArtist, kind.Listening, snapshotAt(1)),
	})

	onAnUncheckedDay := propose(records{
		artistLists: []topList[string]{artistsList(ShortTerm, 1, daftPunk), artistsList(ShortTerm, 9, daftPunk, pendulum)},
		checked:     checkedDays(1, 8),
		items:       knownItems(),
	}, nil, nil)
	assertProposals(t, onAnUncheckedDay, []rule.Proposal{
		logged(pendulum, RuleArtist), status(pendulum, RuleArtist, kind.Listening, snapshotAt(9)),
		logged(daftPunk, RuleArtist), status(daftPunk, RuleArtist, kind.Listening, snapshotAt(1)),
	})
}

func TestPresenceReadsEveryPlace(t *testing.T) {
	deep := deepTrackList(LongTerm, 3, 150, map[int]*topTrackEntry{120: onAlbum(homework)})
	got := propose(records{
		saves:      []save{{homework, "2025-05-01T10:00:00Z"}},
		trackLists: []topList[topTrackEntry]{deep},
		checked:    checkedDays(3, 3),
		items:      knownItems(),
	}, nil, nil)
	assertProposals(t, got, []rule.Proposal{logged(homework, RuleAlbum), status(homework, RuleAlbum, kind.Listened, snapshotAt(3))})
}

var weighingNow = time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)

func weighedAt(now time.Time) rule.Weighing {
	return rule.Weighing{Now: now, HalfLives: kind.DefaultHalfLives()}
}

func songPlay(song string, album int64, at string) play {
	return playTitled(song, song, album, at)
}

func heardOn(r records, editions ...edition) songTallies {
	return songTalliesOf(editions, r, nil)
}

func twoListensAYearApart() records {
	return records{plays: []play{
		songPlay("around", discovery, "2026-12-02T00:00:00Z"), songPlay("veridis", discovery, "2026-12-02T00:00:00Z"),
		songPlay("around", discovery, "2025-12-02T00:00:00Z"), songPlay("veridis", discovery, "2025-12-02T00:00:00Z"),
	}, items: knownItems()}
}

func TestAnAlbumScoresItsDecayedFullListens(t *testing.T) {
	got := listeningMeasures(twoListensAYearApart(), heardOn(twoListensAYearApart(), wholeAlbum(discovery, "around", "veridis")), weighedAt(weighingNow))
	assertMeasures(t, got, []rule.Measure{listening(discovery, 1500)})
}

func TestAnArtistScoresDecayedPlaysOfTracksTheyLead(t *testing.T) {
	r := records{
		plays:   []play{playOf(aroundT, discovery, "2026-12-02T00:00:00Z"), playOf(aroundT, discovery, "2026-09-02T00:00:00Z")},
		credits: []credit{{trackID: aroundT, artistID: daftPunk}, {trackID: aroundT, artistID: pendulum, role: featuredArtist}},
		items:   knownItems(),
	}
	got := listeningMeasures(r, songTallies{}, weighedAt(weighingNow))
	assertMeasures(t, got, []rule.Measure{listening(daftPunk, 1500)})
}

func TestEachKindFadesByItsOwnHalfLife(t *testing.T) {
	r := records{
		plays:   []play{playTitled(externalID(aroundT), "around", discovery, "2025-12-02T00:00:00Z")},
		credits: []credit{{trackID: aroundT, artistID: daftPunk}},
		items:   knownItems(),
	}
	album := edition{albumID: discovery, tracks: []editionTrack{{spotifyID: externalID(aroundT), title: "around", seconds: 200}}}
	got := listeningMeasures(r, heardOn(r, album), weighedAt(weighingNow))
	assertMeasures(t, got, []rule.Measure{listening(daftPunk, 62), listening(discovery, 500)})
}

func TestTheScoreFadesWithWallTime(t *testing.T) {
	got := listeningMeasures(twoListensAYearApart(), heardOn(twoListensAYearApart(), wholeAlbum(discovery, "around", "veridis")), weighedAt(weighingNow.AddDate(1, 0, 0)))
	assertMeasures(t, got, []rule.Measure{listening(discovery, 750)})
}

func TestAPlayAfterNowCountsOnce(t *testing.T) {
	r := records{plays: []play{songPlay("around", discovery, "2026-12-03T00:00:00Z")}, items: knownItems()}
	got := listeningMeasures(r, heardOn(r, wholeAlbum(discovery, "around")), weighedAt(weighingNow))
	assertMeasures(t, got, []rule.Measure{listening(discovery, 1000)})
}

func TestTopListsDoNotScore(t *testing.T) {
	r := records{
		trackLists:  []topList[topTrackEntry]{trackList(LongTerm, 1, onAlbum(discovery))},
		artistLists: []topList[string]{artistsList(ShortTerm, 1, daftPunk)},
		checked:     checkedDays(1, 1),
		items:       knownItems(),
	}
	got := listeningMeasures(r, heardOn(r, wholeAlbum(discovery, "around")), weighedAt(weighingNow))
	assertMeasures(t, got, nil)
}

func TestAnAlbumWithoutATracklistHasNoScore(t *testing.T) {
	got := listeningMeasures(twoListensAYearApart(), songTallies{}, weighedAt(weighingNow))
	assertMeasures(t, got, nil)
}

func listens(itemID, total, recent int64) []rule.Measure {
	return []rule.Measure{{ItemID: itemID, Field: kind.FieldListens, Value: total}, {ItemID: itemID, Field: kind.FieldRecentListens, Value: recent}}
}

func playedSongs(album int64, playsPerSong []int) (edition, records) {
	r := records{items: knownItems()}
	var songs []string
	for i, plays := range playsPerSong {
		song := fmt.Sprintf("song %d", i)
		songs = append(songs, song)
		for range plays {
			r.plays = append(r.plays, songPlay(song, album, weighingNow.Format(time.RFC3339)))
		}
	}
	return wholeAlbum(album, songs...), r
}

func TestAFullListenIsThePlaysThatFourInFiveSongsReach(t *testing.T) {
	for _, c := range []struct {
		playsPerSong []int
		want         int64
	}{
		{[]int{1, 2, 171, 203}, 1000},
		{[]int{11, 64, 65, 69, 76, 85, 89, 93, 94, 99, 106, 141, 182, 220}, 65000},
	} {
		album, r := playedSongs(homework, c.playsPerSong)
		assertMeasures(t, listensMeasures(r, heardOn(r, album), weighingNow), listens(homework, c.want, c.want))
	}
}

func TestPlaysOfASongSplitOverEditionsAddUp(t *testing.T) {
	at := weighingNow.Format(time.RFC3339)
	original := edition{albumID: homework, tracks: []editionTrack{{spotifyID: "h1-one", title: "One", seconds: 200}, {spotifyID: "h1-two", title: "Two", seconds: 200}}}
	anniversary := edition{albumID: homework, tracks: []editionTrack{{spotifyID: "h2-one", title: "One", seconds: 200}, {spotifyID: "h2-two", title: "Two", seconds: 200}}}
	r := records{items: knownItems(), plays: []play{
		{track: "h1-one", album: "h1", title: "One", at: at}, {track: "h2-one", album: "h2", title: "One", at: at},
		{track: "h1-two", album: "h1", title: "Two", at: at}, {track: "h2-two", album: "h2", title: "Two", at: at},
	}}
	r.items.albums["h1"], r.items.albums["h2"] = homework, homework
	assertMeasures(t, listensMeasures(r, heardOn(r, original, anniversary), weighingNow), listens(homework, 2000, 2000))
}

func TestTwoTracksOfOneEditionTitledAlikeKeepTheirOwnPlays(t *testing.T) {
	at := weighingNow.Format(time.RFC3339)
	album := edition{albumID: homework, tracks: []editionTrack{
		{spotifyID: "intro", title: "Intro", seconds: 200}, {spotifyID: "intro-again", title: "Intro", seconds: 200},
	}}
	r := records{items: knownItems(), plays: []play{playTitled("intro", "Intro", homework, at), playTitled("intro", "Intro", homework, at)}}
	if got := heardOn(r, album).wholeListening()[homework]; got != (wholeListening{unheard: 1, heardShare: 500}) {
		t.Fatalf("%+v", got)
	}
}

func TestTheEditionWithTheMostFullListensWins(t *testing.T) {
	at := weighingNow.Format(time.RFC3339)
	original, r := playedSongs(homework, []int{5, 5})
	r.plays = append(r.plays, songPlay("bonus a", homework, at), songPlay("bonus b", homework, at))
	assertMeasures(t, listensMeasures(r, heardOn(r, wholeAlbum(homework, "bonus a", "bonus b"), original), weighingNow), listens(homework, 5000, 5000))
}

func TestRecentFullListensCountOnlyTheLastNinetyDays(t *testing.T) {
	daysAgo := func(days int) string { return weighingNow.AddDate(0, 0, -days).Format(time.RFC3339) }
	r := records{items: knownItems(), plays: []play{songPlay("around", discovery, daysAgo(0)), songPlay("around", discovery, daysAgo(89)), songPlay("around", discovery, daysAgo(91))}}
	assertMeasures(t, listensMeasures(r, heardOn(r, wholeAlbum(discovery, "around")), weighingNow), listens(discovery, 3000, 2000))
}

func TestATrackApMarkedListenedIsLeftOutOfFullListens(t *testing.T) {
	r := records{items: knownItems(), plays: []play{
		playTitled(externalID(aroundT), "around", discovery, weighingNow.Format(time.RFC3339)),
		playTitled(externalID(aroundT), "around", discovery, weighingNow.Format(time.RFC3339)),
	}}
	album := edition{albumID: discovery, tracks: []editionTrack{{spotifyID: externalID(aroundT), title: "around", seconds: 200}, {spotifyID: externalID(veridisT), title: "veridis", seconds: 200}}}
	assertMeasures(t, listensMeasures(r, songTalliesOf([]edition{album}, r, []int64{veridisT}), weighingNow), listens(discovery, 2000, 2000))
}

func TestArtistListensCountTheLastNinetyDaysAndInTotal(t *testing.T) {
	daysAgo := func(days int) string { return weighingNow.AddDate(0, 0, -days).Format(time.RFC3339) }
	r := records{
		plays:   []play{playOf(aroundT, strangers, daysAgo(0)), playOf(aroundT, strangers, daysAgo(89)), playOf(aroundT, strangers, daysAgo(91))},
		credits: []credit{{trackID: aroundT, artistID: daftPunk}},
		items:   knownItems(),
	}
	assertMeasures(t, listensMeasures(r, songTallies{}, weighingNow), listens(daftPunk, 3000, 2000))
}

func TestAPlayExactlyNinetyDaysAgoIsRecent(t *testing.T) {
	r := records{plays: []play{playOf(aroundT, strangers, weighingNow.AddDate(0, 0, -90).Format(time.RFC3339))}, credits: []credit{{trackID: aroundT, artistID: daftPunk}}, items: knownItems()}
	assertMeasures(t, listensMeasures(r, songTallies{}, weighingNow), listens(daftPunk, 1000, 1000))
}

func TestAPlayWithoutATimeCountsAsPlayedNow(t *testing.T) {
	r := records{plays: []play{playOf(aroundT, strangers, "sometime")}, credits: []credit{{trackID: aroundT, artistID: daftPunk}}, items: knownItems()}
	assertMeasures(t, listensMeasures(r, songTallies{}, weighingNow), listens(daftPunk, 1000, 1000))
}

func TestTracksGetPlaysAndAllTimeRank(t *testing.T) {
	got := trackMeasures(records{
		plays: []play{
			playOf(aroundT, discovery, snapshotAt(1)), playOf(aroundT, discovery, snapshotAt(2)), playOf(aroundT, homework, snapshotAt(3)),
		},
		trackLists: []topList[topTrackEntry]{
			trackList(LongTerm, 1, theTrack(aroundT, discovery)),
			deepTrackList(LongTerm, 2, 150, map[int]*topTrackEntry{7: theTrack(aroundT, discovery), 120: theTrack(veridisT, discovery)}),
			trackList(MediumTerm, 3, theTrack(veridisT, discovery)),
		},
		checked: checkedDays(1, 3),
		items:   knownItems(),
	})
	assertMeasures(t, got, []rule.Measure{
		{ItemID: aroundT, Field: kind.FieldAllTimeRank, Value: 7},
		{ItemID: aroundT, Field: kind.FieldPlays, Value: 3},
	})
}

func TestAlbumsGetThePlaysOfTheirTracks(t *testing.T) {
	got := albumMeasures(records{
		plays: []play{
			playOf(aroundT, discovery, snapshotAt(1)), playOf(veridisT, discovery, snapshotAt(2)), playOf(aroundT, homework, snapshotAt(3)),
			{track: "a-track-on-an-unknown-album", album: "an-unknown-album", at: snapshotAt(4)},
		},
		items: knownItems(),
	})
	assertMeasures(t, got, []rule.Measure{
		{ItemID: discovery, Field: kind.FieldPlays, Value: 2},
		{ItemID: homework, Field: kind.FieldPlays, Value: 1},
	})
}

func TestSpotifyProposerReadsStoredRecords(t *testing.T) {
	ctx := context.Background()
	d, err := db.Open(ctx, filepath.Join(t.TempDir(), "log.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	seed := `
		INSERT INTO item (id, kind, slug) VALUES (1, 'artist', 'pendulum'), (2, 'artist', 'daft-punk'), (3, 'album', 'discovery'), (4, 'artist', 'strangers');
		INSERT INTO item_identity (item_id, source, external_id) VALUES
			(1, 'spotify-artist', 'pend'), (2, 'spotify-artist', 'daft'), (3, 'spotify-album', 'disc'), (4, 'spotify-artist', 'str');
		INSERT INTO record_claim (source, external_id, data, fetched_at, changed_at) VALUES
			('spotify-album', 'disc', '{}', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z');
		INSERT INTO link (asserted_source, asserted_external_id, from_source, from_external_id, type, to_source, to_external_id) VALUES
			('spotify-album', 'disc', 'spotify-album', 'disc', 'by', 'spotify-artist', 'daft');
		INSERT INTO record_observation (about_source, about_external_id, source, signal, key, observed_at, data) VALUES
			('spotify', 'top-artist-list:short_term', 'spotify', 'top-artist-list', 'top-artist-list:short_term:2026-01-01', '2026-01-01T03:00:00Z',
				'{"range":"short_term","day":"2026-01-01","depth":"all","entries":["pend",null]}'),
			('spotify', 'top-lists-checked', 'spotify', 'top-lists-checked', 'top-lists-checked:2026-01-01', '2026-01-01T03:00:00Z', '{"day":"2026-01-01"}'),
			('spotify', 'top-lists-checked', 'spotify', 'top-lists-checked', 'top-lists-checked:2026-01-02', '2026-01-02T03:00:00Z', '{"day":"2026-01-02"}'),
			('spotify-album', 'disc', 'spotify', 'saved', 'saved:disc:2025-05-01T10:00:00Z', '2025-05-01T10:00:00Z', '{}'),
			('spotify-album', 'disc', 'spotify', 'unsaved', 'unsaved:disc:2025-09-01', '2025-09-01T03:00:00Z', '{}'),
			('spotify-track-id', 't1', 'spotify', 'play', 'play:2025-07-01T10:00:00.589Z:t1', '2025-07-01T10:00:00.589Z', '{"trackId":"t1","albumId":"disc"}'),
			('spotify', 'top-artist-list:short_term', 'letterboxd', 'top-artist-list', 'top-artist-list:short_term:2026-01-01', '2026-01-01T03:00:00Z',
				'{"range":"short_term","day":"2026-01-01","depth":"all","entries":["str"]}');`
	if _, err := d.Exec(seed); err != nil {
		t.Fatal(err)
	}
	got, err := Proposer.Propose(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	assertProposals(t, got, []rule.Proposal{
		logged(pendulum, RuleArtist), status(pendulum, RuleArtist, kind.Listening, "2026-01-01T03:00:00Z"),
		logged(daftPunk, RuleArtist), status(daftPunk, RuleArtist, kind.Listened, "2025-05-01T10:00:00Z"),
		logged(discovery, RuleAlbum), status(discovery, RuleAlbum, kind.Listened, "2025-07-01T10:00:00Z"),
	})
	if Proposer.Source != "spotify" {
		t.Errorf("source = %s", Proposer.Source)
	}
	if _, err := rule.Run(ctx, d, Proposer, "public", weighedAt(weighingNow)); err != nil {
		t.Errorf("running the proposals = %v", err)
	}
}

const (
	albumD int64 = 4
	trackG int64 = 7
)

func openListening(t *testing.T) (context.Context, *sql.DB) {
	t.Helper()
	ctx := context.Background()
	d, err := db.Open(ctx, filepath.Join(t.TempDir(), "log.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	seed := `
		INSERT INTO item (id, kind, slug) VALUES
			(1, 'artist', 'a'), (2, 'artist', 'b'), (3, 'artist', 'c'), (4, 'album', 'd'), (5, 'artist', 'e'), (6, 'album', 'f');
		INSERT INTO item_identity (item_id, source, external_id) VALUES
			(1, 'spotify-artist', 'a'), (2, 'spotify-artist', 'b'), (3, 'spotify-artist', 'c'),
			(4, 'spotify-album', 'd'), (5, 'spotify-artist', 'e'), (6, 'spotify-album', 'f');
		INSERT INTO record_claim (source, external_id, data, fetched_at, changed_at) VALUES
			('spotify-album', 'd', '{}', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z');
		INSERT INTO link (asserted_source, asserted_external_id, from_source, from_external_id, type, to_source, to_external_id) VALUES
			('spotify-album', 'd', 'spotify-album', 'd', 'by', 'spotify-artist', 'a');
		INSERT INTO record_observation (about_source, about_external_id, source, signal, key, observed_at, data) VALUES
			('spotify', 'top-track-list:medium_term', 'spotify', 'top-track-list', 'top-track-list:medium_term:2026-01-01', '2026-01-01T03:00:00Z',
				'{"range":"medium_term","day":"2026-01-01","depth":"all","entries":[{"track":"g","album":"d"}]}'),
			('spotify', 'top-lists-checked', 'spotify', 'top-lists-checked', 'top-lists-checked:2026-01-01', '2026-01-01T03:00:00Z', '{"day":"2026-01-01"}'),
			('spotify-track-id', 'g', 'spotify', 'play', 'play:1', '2026-01-01T03:00:00Z', '{"trackId":"g","albumId":"d"}'),
			('spotify-track-id', 'g', 'spotify', 'play', 'play:2', '2026-01-01T03:00:00Z', '{"trackId":"g","albumId":"d"}'),
			('spotify-track-id', 'g', 'spotify', 'play', 'play:3', '2026-01-01T03:00:00Z', '{"trackId":"g","albumId":"d"}');
		INSERT INTO entry (item_id) VALUES (1), (2), (3), (4), (6);`
	if _, err := d.ExecContext(ctx, seed); err != nil {
		t.Fatal(err)
	}
	return ctx, d
}

func listening(itemID, value int64) rule.Measure {
	return rule.Measure{ItemID: itemID, Field: kind.FieldListening, Value: value}
}

func assertMeasures(t *testing.T, got, want []rule.Measure) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("measures = %+v\nwant %+v", got, want)
	}
}

func TestListeningIsMeasuredFromStoredPlays(t *testing.T) {
	ctx, d := openListening(t)
	if _, err := d.Exec(`INSERT INTO record_reading (source, external_id, version, reading) VALUES ('spotify-album', 'd', 1, '{"tracks":1,"tracklist":[{"spotify_id":"g","title":"G","duration":200}]}')`); err != nil {
		t.Fatal(err)
	}
	got, err := measured(ctx, d, weighedAt(time.Date(2026, 1, 1, 3, 0, 0, 0, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}
	assertMeasures(t, got, []rule.Measure{
		{ItemID: albumD, Field: kind.FieldBackToBackPlays, Value: 3}, {ItemID: albumD, Field: kind.FieldHeardShare, Value: 1000},
		listening(albumD, 3000), {ItemID: albumD, Field: kind.FieldListens, Value: 3000},
		{ItemID: albumD, Field: kind.FieldPlays, Value: 3}, {ItemID: albumD, Field: kind.FieldRecentListens, Value: 3000},
	})
}

func TestListeningIsOnlyForAlbumsAndArtists(t *testing.T) {
	ctx, d := openListening(t)
	if _, err := d.Exec(`INSERT INTO item (id, kind, slug) VALUES (7, 'track', 'g'); INSERT INTO entry (item_id) VALUES (7)`); err != nil {
		t.Fatal(err)
	}
	got, err := measured(ctx, d, weighedAt(weighingNow))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range got {
		if m.ItemID == 7 && m.Field == kind.FieldListening {
			t.Errorf("a track got listening: %+v", m)
		}
	}
}

func TestATrackIsMeasuredFromStoredPlaysAndLists(t *testing.T) {
	ctx, d := openListening(t)
	if _, err := d.Exec(`
		INSERT INTO item (id, kind, slug) VALUES (7, 'track', 'g');
		INSERT INTO item_identity (item_id, source, external_id) VALUES (7, 'spotify-track-id', 'g');
		INSERT INTO record_observation (about_source, about_external_id, source, signal, key, observed_at, data) VALUES
			('spotify', 'top-track-list:long_term', 'spotify', 'top-track-list', 'top-track-list:long_term:2026-01-01', '2026-01-01T03:00:00Z',
				'{"range":"long_term","day":"2026-01-01","depth":"top-100","entries":[null,{"track":"g","album":"d"}]}')`); err != nil {
		t.Fatal(err)
	}
	got, err := measured(ctx, d, weighedAt(weighingNow))
	if err != nil {
		t.Fatal(err)
	}
	var ofTheTrack []rule.Measure
	for _, m := range got {
		if m.ItemID == trackG {
			ofTheTrack = append(ofTheTrack, m)
		}
	}
	assertMeasures(t, ofTheTrack, []rule.Measure{
		{ItemID: trackG, Field: kind.FieldAllTimeRank, Value: 2},
		{ItemID: trackG, Field: kind.FieldPlays, Value: 3},
	})
}

func TestAPlayedTrackIsListenedFromItsFirstPlay(t *testing.T) {
	got := propose(records{
		plays: []play{playOf(aroundT, discovery, "2026-11-20T08:00:00.000Z"), playOf(aroundT, discovery, "2026-11-14T15:54:00.000Z")},
		items: identities{albums: map[string]int64{}, artists: map[string]int64{}, tracks: map[string]int64{externalID(aroundT): aroundT}},
	}, nil, nil)
	assertProposals(t, got, []rule.Proposal{logged(aroundT, RuleTrack), status(aroundT, RuleTrack, kind.Listened, "2026-11-14T15:54:00Z")})
}

func TestATrackWithoutPlaysSaysNothing(t *testing.T) {
	got := propose(records{
		trackLists: []topList[topTrackEntry]{trackList(ShortTerm, 1, theTrack(aroundT, discovery))},
		items:      identities{albums: map[string]int64{}, artists: map[string]int64{}, tracks: map[string]int64{externalID(aroundT): aroundT}},
	}, nil, nil)
	assertProposals(t, got, nil)
}

func TestATrackPlayedFromASingleLogsItsAlbumInstead(t *testing.T) {
	releases := []release{
		{trackID: aroundT, albumID: discovery, albumType: AlbumTypeAlbum},
		{trackID: aroundT, albumID: homework, albumType: AlbumTypeSingle},
		{trackID: oneMoreT, albumID: alive, albumType: AlbumTypeSingle},
		{trackID: oneMoreT, albumID: strangers, albumType: AlbumTypeCompilation},
	}
	got := propose(records{
		plays: []play{playOf(aroundT, homework, "2025-07-01T10:00:00Z"), playOf(oneMoreT, strangers, "2025-08-01T10:00:00Z")},
		items: knownItems(),
	}, nil, releases)
	assertProposals(t, got, []rule.Proposal{
		logged(discovery, RuleAlbum), status(discovery, RuleAlbum, kind.Listened, "2025-07-01T10:00:00Z"),
		status(strangers, RuleAlbum, kind.Listened, "2025-08-01T10:00:00Z"),
		status(homework, RuleAlbum, kind.Listened, "2025-07-01T10:00:00Z"),
		logged(alive, RuleAlbum), status(alive, RuleAlbum, kind.Listened, "2025-08-01T10:00:00Z"),
		logged(aroundT, RuleTrack), status(aroundT, RuleTrack, kind.Listened, "2025-07-01T10:00:00Z"),
		logged(oneMoreT, RuleTrack), status(oneMoreT, RuleTrack, kind.Listened, "2025-08-01T10:00:00Z"),
	})
}

func TestAnAlbumCountsItsUnplayedTracksOfAMinuteOrMore(t *testing.T) {
	interlude := editionTrack{spotifyID: "interlude", seconds: 30}
	played := []play{playOf(aroundT, discovery, "2025-07-01T10:00:00Z"), playOf(oneMoreT, homework, "2025-07-02T10:00:00Z")}
	editions := []edition{
		{albumID: discovery, tracks: []editionTrack{{spotifyID: externalID(aroundT), seconds: 200}, {spotifyID: externalID(veridisT), seconds: 200}}},
		{albumID: homework, tracks: []editionTrack{{spotifyID: externalID(oneMoreT), seconds: 200}, interlude}},
	}
	got := wholeListeningMeasures(songTalliesOf(editions, records{plays: played, items: knownItems()}, nil))
	want := []rule.Measure{
		{ItemID: discovery, Field: kind.FieldHeardShare, Value: 500}, {ItemID: discovery, Field: kind.FieldUnheardTracks, Value: 1},
		{ItemID: homework, Field: kind.FieldHeardShare, Value: 1000}, {ItemID: homework, Field: kind.FieldBackToBackPlays, Value: 1},
	}
	slices.SortFunc(want, inMeasureOrder)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("measures = %+v", got)
	}
}

func TestTheEditionWithFewestUnheardTracksCounts(t *testing.T) {
	editions := []edition{
		{albumID: discovery, tracks: []editionTrack{{spotifyID: externalID(aroundT), seconds: 200}, {spotifyID: "bonus", seconds: 200}}},
		{albumID: discovery, tracks: []editionTrack{{spotifyID: externalID(aroundT), seconds: 200}}},
	}
	got := wholeListeningMeasures(songTalliesOf(editions, records{plays: []play{playOf(aroundT, discovery, "2025-07-01T10:00:00Z")}, items: knownItems()}, nil))
	if want := []rule.Measure{{ItemID: discovery, Field: kind.FieldBackToBackPlays, Value: 1}, {ItemID: discovery, Field: kind.FieldHeardShare, Value: 1000}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("measures = %+v", got)
	}
}

func TestATrackApMarkedListenedCountsAsHeard(t *testing.T) {
	editions := []edition{
		{albumID: discovery, tracks: []editionTrack{{spotifyID: externalID(aroundT), seconds: 200}, {spotifyID: externalID(veridisT), seconds: 200}}},
	}
	got := wholeListeningMeasures(songTalliesOf(editions, records{plays: []play{playOf(aroundT, discovery, "2025-07-01T10:00:00Z")}, items: knownItems()}, []int64{veridisT}))
	if want := []rule.Measure{{ItemID: discovery, Field: kind.FieldBackToBackPlays, Value: 1}, {ItemID: discovery, Field: kind.FieldHeardShare, Value: 1000}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("measures = %+v", got)
	}
}

func TestARemixOrBonusTrackIsNotPartOfTheWhole(t *testing.T) {
	editions := []edition{
		{albumID: discovery, tracks: []editionTrack{
			{spotifyID: externalID(aroundT), title: "Around", seconds: 200},
			{spotifyID: "remix", title: "Around - Holy Ghost! Remix", seconds: 300},
			{spotifyID: "bonus", title: "Veridis (Bonus Track)", seconds: 300},
		}},
	}
	got := wholeListeningMeasures(songTalliesOf(editions, records{plays: []play{playOf(aroundT, discovery, "2025-07-01T10:00:00Z")}, items: knownItems()}, nil))
	if want := []rule.Measure{{ItemID: discovery, Field: kind.FieldBackToBackPlays, Value: 1}, {ItemID: discovery, Field: kind.FieldHeardShare, Value: 1000}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("measures = %+v", got)
	}
}

func TestAnAlbumOfOnlyLiveTracksCountsThemAll(t *testing.T) {
	editions := []edition{
		{albumID: alive, tracks: []editionTrack{
			{spotifyID: externalID(aroundT), title: "Around - Live", seconds: 200},
			{spotifyID: "unplayed", title: "Veridis - Live", seconds: 200},
		}},
	}
	got := wholeListeningMeasures(songTalliesOf(editions, records{plays: []play{playOf(aroundT, alive, "2025-07-01T10:00:00Z")}, items: knownItems()}, nil))
	if want := []rule.Measure{{ItemID: alive, Field: kind.FieldHeardShare, Value: 500}, {ItemID: alive, Field: kind.FieldUnheardTracks, Value: 1}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("measures = %+v", got)
	}
}

func TestBackToBackPlaysAreTheFewestPlaysOfAnyTrack(t *testing.T) {
	editions := []edition{
		{albumID: discovery, tracks: []editionTrack{{spotifyID: externalID(aroundT), seconds: 200}, {spotifyID: externalID(veridisT), seconds: 200}}},
	}
	played := []play{
		playOf(aroundT, discovery, "2025-07-01T10:00:00Z"), playOf(aroundT, discovery, "2025-07-02T10:00:00Z"), playOf(aroundT, discovery, "2025-07-03T10:00:00Z"),
		playOf(veridisT, discovery, "2025-07-01T10:05:00Z"), playOf(veridisT, discovery, "2025-07-02T10:05:00Z"),
	}
	got := wholeListeningMeasures(songTalliesOf(editions, records{plays: played, items: knownItems()}, nil))
	if want := []rule.Measure{{ItemID: discovery, Field: kind.FieldBackToBackPlays, Value: 2}, {ItemID: discovery, Field: kind.FieldHeardShare, Value: 1000}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("measures = %+v", got)
	}
}

func TestEveryArtistCreditedOnAPlayedTrackIsListenedFromItsFirstPlay(t *testing.T) {
	got := propose(records{
		plays:   []play{playOf(aroundT, discovery, "2025-07-01T10:00:00Z"), playOf(aroundT, discovery, "2025-06-01T10:00:00Z")},
		credits: []credit{{trackID: aroundT, artistID: daftPunk}, {trackID: aroundT, artistID: pendulum, role: featuredArtist}, {trackID: veridisT, artistID: strangers}},
		items:   knownItems(),
	}, nil, nil)
	assertProposals(t, got, []rule.Proposal{
		logged(pendulum, RuleArtist), status(pendulum, RuleArtist, kind.Listened, "2025-06-01T10:00:00Z"),
		logged(daftPunk, RuleArtist), status(daftPunk, RuleArtist, kind.Listened, "2025-06-01T10:00:00Z"),
		status(discovery, RuleAlbum, kind.Listened, "2025-06-01T10:00:00Z"),
		logged(aroundT, RuleTrack), status(aroundT, RuleTrack, kind.Listened, "2025-06-01T10:00:00Z"),
	})
}

func TestAnArtistListedBeforeTheirFirstPlayIsListenedFromTheListing(t *testing.T) {
	r := storedOnChange(append(snapshots(daftPunk, 1, 2), listed(ShortTerm, 3)))
	r.plays = []play{playOf(aroundT, discovery, snapshotAt(5))}
	r.credits = []credit{{trackID: aroundT, artistID: daftPunk}}
	got := propose(r, nil, nil)
	assertProposals(t, got, []rule.Proposal{
		logged(daftPunk, RuleArtist), status(daftPunk, RuleArtist, kind.Listened, snapshotAt(3)),
		status(discovery, RuleAlbum, kind.Listened, "2026-01-06T03:00:00Z"),
		logged(aroundT, RuleTrack), status(aroundT, RuleTrack, kind.Listened, "2026-01-06T03:00:00Z"),
	})
}

func TestArtistsGetThePlaysOfTracksTheyLead(t *testing.T) {
	got := artistMeasures(records{
		plays: []play{
			playOf(aroundT, discovery, snapshotAt(1)), playOf(aroundT, discovery, snapshotAt(2)), playOf(veridisT, discovery, snapshotAt(3)),
		},
		credits: []credit{{trackID: aroundT, artistID: daftPunk}, {trackID: aroundT, artistID: pendulum, role: featuredArtist}, {trackID: veridisT, artistID: daftPunk}},
		items:   knownItems(),
	})
	assertMeasures(t, got, []rule.Measure{
		{ItemID: daftPunk, Field: kind.FieldPlays, Value: 3},
	})
}

func TestAFeaturedArtistGetsNoListens(t *testing.T) {
	r := records{
		plays:   []play{playOf(aroundT, discovery, weighingNow.Format(time.RFC3339))},
		credits: []credit{{trackID: aroundT, artistID: pendulum, role: featuredArtist}},
		items:   knownItems(),
	}
	if got := listensMeasures(r, songTallies{}, weighingNow); len(got) != 0 {
		t.Fatalf("featured artist got listens %v", got)
	}
}

func TestListenedPlaysTallyAlbumSongsAndCreditOnlyLeadingArtists(t *testing.T) {
	r := records{
		plays:   []play{playOf(aroundT, discovery, "2026-11-01T00:00:00Z"), playOf(aroundT, discovery, "2026-11-02T00:00:00Z")},
		credits: []credit{{trackID: aroundT, artistID: daftPunk}, {trackID: aroundT, artistID: pendulum, role: featuredArtist}},
		items:   knownItems(),
	}
	album := edition{albumID: discovery, tracks: []editionTrack{{spotifyID: externalID(aroundT), title: "around", seconds: 200}}}
	got := listenedPlays(r, heardOn(r, album), weighingNow)
	albums := got.ByKind[kind.Album]
	if len(albums.Plays) != 2 || albums.Plays[0] != (timeline.Play{Tally: 0, At: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), Plays: 1}) || albums.Plays[1].Plays != 1 {
		t.Errorf("album plays = %+v, want two plays of the one song", albums.Plays)
	}
	if scores := albums.Scores(map[int64]float64{0: 2}); scores[discovery] != 2 {
		t.Errorf("album scores = %v, want discovery at 2", scores)
	}
	artists := got.ByKind[kind.Artist].Plays
	if len(artists) != 2 || artists[0].Tally != daftPunk || artists[1].Tally != daftPunk || artists[0].Plays != 1 || artists[1].Plays != 1 {
		t.Errorf("artist plays = %+v, want two of daft punk at 1", artists)
	}
	if len(got.Every) != 2 {
		t.Errorf("every = %v, want 2 times", got.Every)
	}
}

func TestListenedPlaysTakeNowForAnUnreadableOrLaterTime(t *testing.T) {
	r := records{plays: []play{songPlay("around", discovery, "someday"), songPlay("around", discovery, "2026-12-03T00:00:00Z")}, items: knownItems()}
	got := listenedPlays(r, heardOn(r, wholeAlbum(discovery, "around")), weighingNow)
	for _, p := range got.ByKind[kind.Album].Plays {
		if !p.At.Equal(weighingNow) {
			t.Errorf("play at %v, want now", p.At)
		}
	}
	if !slices.Equal(got.Every, []time.Time{weighingNow, weighingNow}) {
		t.Errorf("every = %v, want now twice", got.Every)
	}
}

func TestListeningMeasuresEqualTheTimelineRightEdge(t *testing.T) {
	r := records{
		plays: []play{
			playOf(aroundT, discovery, "2026-01-10T00:00:00Z"), playOf(aroundT, discovery, "2026-01-11T00:00:00Z"), playOf(aroundT, discovery, "2026-02-11T00:00:00Z"),
			playOf(oneMoreT, homework, "2026-06-01T00:00:00Z"), playOf(oneMoreT, homework, "2026-11-20T00:00:00Z"),
			playOf(veridisT, alive, "2026-09-01T00:00:00Z"), playOf(veridisT, alive, "2026-09-02T00:00:00Z"), playOf(veridisT, alive, "2026-09-03T00:00:00Z"),
			playOf(veridisT, alive, "2026-12-01T00:00:00Z"), playOf(aroundT, homework, "2026-12-01T12:00:00Z"),
		},
		credits: []credit{
			{trackID: aroundT, artistID: daftPunk}, {trackID: oneMoreT, artistID: pendulum},
			{trackID: oneMoreT, artistID: strangers, role: featuredArtist}, {trackID: veridisT, artistID: strangers},
		},
		items: knownItems(),
	}
	for _, p := range []struct {
		songs []string
		album int64
		at    []string
	}{
		{[]string{"d1", "d2"}, discovery, []string{"2026-01-10T00:00:00Z", "2026-01-11T00:00:00Z", "2026-02-11T00:00:00Z"}},
		{[]string{"h1"}, homework, []string{"2026-06-01T00:00:00Z", "2026-11-20T00:00:00Z"}},
		{[]string{"a1", "a2"}, alive, []string{"2026-09-01T00:00:00Z", "2026-09-02T00:00:00Z", "2026-09-03T00:00:00Z", "2026-12-01T00:00:00Z"}},
	} {
		for _, song := range p.songs {
			for _, at := range p.at {
				r.plays = append(r.plays, songPlay(song, p.album, at))
			}
		}
	}
	r.plays = append(r.plays, songPlay("d2", discovery, "2026-03-01T00:00:00Z"))
	albums := heardOn(r, wholeAlbum(discovery, "d1", "d2"), wholeAlbum(homework, "h1"), wholeAlbum(alive, "a1", "a2"))
	w := weighedAt(weighingNow)
	measures := listeningMeasures(r, albums, w)
	listened := listenedPlays(r, albums, w.Now)
	itemsOfKind := map[string][]int64{kind.Artist: {daftPunk, pendulum, strangers}, kind.Album: {discovery, homework, alive}}
	for _, k := range []string{kind.Artist, kind.Album} {
		edge := timeline.Build(timeline.Input{
			Listening: listened.ByKind[k],
			Every:     listened.Every,
			HalfLife:  w.HalfLives[k],
			Now:       w.Now,
			Ranks:     func(int64) timeline.Eligibility { return timeline.Ranked },
		})
		last := edge.Months[len(edge.Months)-1]
		var got []int64
		for _, s := range last.Top {
			got = append(got, s.ItemID)
		}
		var listed []rule.Measure
		for _, m := range measures {
			if slices.Contains(itemsOfKind[k], m.ItemID) {
				listed = append(listed, m)
			}
		}
		slices.SortFunc(listed, func(a, b rule.Measure) int {
			return cmp.Or(cmp.Compare(b.Value, a.Value), cmp.Compare(b.ItemID, a.ItemID))
		})
		var want []int64
		for _, m := range listed {
			want = append(want, m.ItemID)
		}
		if len(want) < 3 || !slices.Equal(got, want) {
			t.Errorf("%s right edge = %v, want the listening order %v", k, got, want)
		}
	}
}

func measured(ctx context.Context, q record.Queryer, w rule.Weighing) ([]rule.Measure, error) {
	prepared, err := Proposer.Prepare(ctx, q, w)
	return prepared.Measures, err
}

type heardPlays struct {
	ByKind map[string]timeline.Listening
	Every  []time.Time
}

func listenedPlays(r records, albums songTallies, now time.Time) heardPlays {
	return heardPlays{
		ByKind: map[string]timeline.Listening{kind.Artist: artistPlays(r, now), kind.Album: albumSongPlays(albums, now)},
		Every:  everyPlayAt(r, now),
	}
}
