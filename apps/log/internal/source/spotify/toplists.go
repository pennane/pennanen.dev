package spotify

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
)

const SummedPlaces = 100

type topList[E any] struct {
	timeRange TimeRange
	day       string
	at        string
	entries   []*E
}

type checkedDay struct {
	day string
	at  string
}

type save struct {
	itemID int64
	at     string
}

type play struct {
	track string
	album string
	at    string
}

type identities struct {
	albums  map[string]int64
	artists map[string]int64
	tracks  map[string]int64
}

type records struct {
	saves       []save
	plays       []play
	trackLists  []topList[topTrackEntry]
	artistLists []topList[string]
	checked     []checkedDay
	credits     []credit
	items       identities
}

type weightedList[E any] struct {
	list        topList[E]
	checkedDays int
}

func inListOrder[E any](lists []topList[E]) []topList[E] {
	return slices.SortedFunc(slices.Values(lists), func(a, b topList[E]) int {
		return cmp.Or(cmp.Compare(a.timeRange, b.timeRange), cmp.Compare(a.day, b.day), cmp.Compare(a.at, b.at))
	})
}

func distinctCheckedDays(checked []checkedDay) []string {
	days := make([]string, 0, len(checked))
	for _, c := range checked {
		days = append(days, c.day)
	}
	return slices.Compact(slices.Sorted(slices.Values(days)))
}

func weightedLists[E any](lists []topList[E], checked []checkedDay) []weightedList[E] {
	days := distinctCheckedDays(checked)
	ordered := inListOrder(lists)
	weighted := make([]weightedList[E], 0, len(ordered))
	for i, list := range ordered {
		from, _ := slices.BinarySearch(days, list.day)
		until := len(days)
		if i+1 < len(ordered) && ordered[i+1].timeRange == list.timeRange {
			until, _ = slices.BinarySearch(days, ordered[i+1].day)
		}
		weighted = append(weighted, weightedList[E]{list: list, checkedDays: max(until-from, 0)})
	}
	return weighted
}

func summedPlaces[E any](list topList[E], score func(entry E, points float64)) {
	length := min(len(list.entries), SummedPlaces)
	for i, entry := range list.entries[:length] {
		if entry == nil {
			continue
		}
		place := i + 1
		score(*entry, float64(length-place+1)/float64(length))
	}
}

func newestList[E any](lists []topList[E], timeRange TimeRange) []topList[E] {
	var newest []topList[E]
	for _, list := range inListOrder(lists) {
		if list.timeRange == timeRange {
			newest = []topList[E]{list}
		}
	}
	return newest
}

func loadRecords(ctx context.Context, q record.Queryer) (records, error) {
	var r records
	var err error
	if r.saves, err = savesOfAlbums(ctx, q); err != nil {
		return records{}, err
	}
	if r.plays, err = playsOfTracks(ctx, q); err != nil {
		return records{}, err
	}
	if r.trackLists, err = topLists[topTrackEntry](ctx, q, record.SignalTopTrackList); err != nil {
		return records{}, err
	}
	if r.artistLists, err = topLists[string](ctx, q, record.SignalTopArtistList); err != nil {
		return records{}, err
	}
	if r.checked, err = checkedDaysOfTopLists(ctx, q); err != nil {
		return records{}, err
	}
	if r.credits, err = creditsOfTracks(ctx, q); err != nil {
		return records{}, err
	}
	if r.items, err = spotifyIdentities(ctx, q); err != nil {
		return records{}, err
	}
	return r, nil
}

func savesOfAlbums(ctx context.Context, q record.Queryer) ([]save, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT item_id, observed_at FROM observation
		WHERE source = ? AND signal = ?
		ORDER BY item_id, observed_at, id`,
		ObservationSource, record.SignalSaved)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	saves := []save{}
	for rows.Next() {
		var s save
		if err := rows.Scan(&s.itemID, &s.at); err != nil {
			return nil, err
		}
		saves = append(saves, s)
	}
	return saves, rows.Err()
}

func playsOfTracks(ctx context.Context, q record.Queryer) ([]play, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT about_external_id, coalesce(json_extract(data, '$.albumId'), ''), observed_at FROM record_observation
		WHERE source = ? AND signal = ? AND about_source = ?
		ORDER BY observed_at, id`,
		ObservationSource, record.SignalPlay, record.SourceSpotifyTrackID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	plays := []play{}
	for rows.Next() {
		var p play
		if err := rows.Scan(&p.track, &p.album, &p.at); err != nil {
			return nil, err
		}
		plays = append(plays, p)
	}
	return plays, rows.Err()
}

type storedTopList[E any] struct {
	Range   TimeRange `json:"range"`
	Day     string    `json:"day"`
	Entries []*E      `json:"entries"`
}

func topLists[E any](ctx context.Context, q record.Queryer, signal string) ([]topList[E], error) {
	rows, err := q.QueryContext(ctx, `
		SELECT key, observed_at, data FROM record_observation
		WHERE source = ? AND signal = ?
		ORDER BY observed_at, id`,
		ObservationSource, signal)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	lists := []topList[E]{}
	for rows.Next() {
		var key, at string
		var data []byte
		if err := rows.Scan(&key, &at, &data); err != nil {
			return nil, err
		}
		var stored storedTopList[E]
		if err := json.Unmarshal(data, &stored); err != nil {
			return nil, fmt.Errorf("top list %s: %w", key, err)
		}
		lists = append(lists, topList[E]{timeRange: stored.Range, day: stored.Day, at: at, entries: stored.Entries})
	}
	return lists, rows.Err()
}

func checkedDaysOfTopLists(ctx context.Context, q record.Queryer) ([]checkedDay, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT key, observed_at, data FROM record_observation
		WHERE source = ? AND signal = ?
		ORDER BY observed_at, id`,
		ObservationSource, record.SignalTopListsChecked)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	checked := []checkedDay{}
	for rows.Next() {
		var key, at string
		var data []byte
		if err := rows.Scan(&key, &at, &data); err != nil {
			return nil, err
		}
		var stored struct {
			Day string `json:"day"`
		}
		if err := json.Unmarshal(data, &stored); err != nil {
			return nil, fmt.Errorf("top lists checked %s: %w", key, err)
		}
		checked = append(checked, checkedDay{day: stored.Day, at: at})
	}
	return checked, rows.Err()
}

func spotifyIdentities(ctx context.Context, q record.Queryer) (identities, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT source, external_id, item_id FROM item_identity WHERE source IN (?, ?, ?)`,
		record.SourceSpotifyAlbum, record.SourceSpotifyArtist, record.SourceSpotifyTrackID)
	if err != nil {
		return identities{}, err
	}
	defer rows.Close()
	known := identities{albums: map[string]int64{}, artists: map[string]int64{}, tracks: map[string]int64{}}
	bySource := map[string]map[string]int64{
		record.SourceSpotifyAlbum:   known.albums,
		record.SourceSpotifyArtist:  known.artists,
		record.SourceSpotifyTrackID: known.tracks,
	}
	for rows.Next() {
		var source, externalID string
		var itemID int64
		if err := rows.Scan(&source, &externalID, &itemID); err != nil {
			return identities{}, err
		}
		bySource[source][externalID] = itemID
	}
	return known, rows.Err()
}
