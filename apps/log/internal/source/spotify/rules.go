package spotify

import (
	"cmp"
	"context"
	"maps"
	"math"
	"regexp"
	"slices"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/rule"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

const (
	RuleArtist = "spotify-artist"
	RuleAlbum  = "spotify-album"
	RuleTrack  = "spotify-track"
)

const secondLayout = "2006-01-02T15:04:05Z"

var Proposer = rule.Proposer{Source: record.SourceSpotify, Propose: loadAndPropose, Measure: measure}

type mainArtist struct {
	albumID  int64
	artistID int64
}

type credit struct {
	trackID  int64
	artistID int64
}

type release struct {
	trackID   int64
	albumID   int64
	albumType string
}

var mainReleaseTypes = []string{AlbumTypeAlbum, AlbumTypeSingle}

const shortestHeardTrackSeconds = 60

type editionTrack struct {
	spotifyID string
	title     string
	seconds   int64
}

type edition struct {
	albumID int64
	tracks  []editionTrack
}

type heardTimes struct {
	firstSaved string
	firstHeard string
	firstMain  string
}

type artistSnapshot struct {
	at        string
	shortTerm map[int64]struct{}
}

func propose(r records, mainArtists []mainArtist, releases []release) []rule.Proposal {
	albums := map[int64]heardTimes{}
	for _, s := range r.saves {
		album := albums[s.itemID]
		album.firstSaved = earlier(album.firstSaved, atSecond(s.at))
		albums[s.itemID] = album
	}
	heard := func(albumExternalID, at string) {
		itemID, known := r.items.albums[albumExternalID]
		if !known {
			return
		}
		album := albums[itemID]
		album.firstHeard = earlier(album.firstHeard, atSecond(at))
		albums[itemID] = album
	}
	for _, list := range r.trackLists {
		for _, entry := range list.entries {
			if entry != nil {
				heard(entry.Album, list.at)
			}
		}
	}
	firstPlayed := map[int64]string{}
	for _, p := range r.plays {
		heard(p.album, p.at)
		if itemID, known := r.items.tracks[p.track]; known {
			firstPlayed[itemID] = earlier(firstPlayed[itemID], atSecond(p.at))
		}
	}
	for albumID, firstPlayedOn := range mainReleasesOf(releases, firstPlayed) {
		album := albums[albumID]
		album.firstHeard = earlier(album.firstHeard, firstPlayedOn)
		album.firstMain = firstPlayedOn
		albums[albumID] = album
	}
	firstListed := map[int64]string{}
	for _, list := range r.artistLists {
		for _, itemID := range r.items.artistsIn(list) {
			firstListed[itemID] = earlier(firstListed[itemID], atSecond(list.at))
		}
	}
	snapshots := artistSnapshots(r)
	firstThroughWorks := map[int64]string{}
	for _, link := range mainArtists {
		if saved := albums[link.albumID].firstSaved; saved != "" {
			firstThroughWorks[link.artistID] = earlier(firstThroughWorks[link.artistID], saved)
		}
	}
	for _, c := range r.credits {
		if played, wasPlayed := firstPlayed[c.trackID]; wasPlayed {
			firstThroughWorks[c.artistID] = earlier(firstThroughWorks[c.artistID], played)
		}
	}
	byItem := map[int64][]rule.Proposal{}
	for itemID, album := range albums {
		byItem[itemID] = append(byItem[itemID], albumProposals(itemID, album)...)
	}
	for itemID, listed := range firstListed {
		byItem[itemID] = append(byItem[itemID], artistProposals(itemID, listed, snapshots, firstThroughWorks[itemID])...)
	}
	for itemID, throughWorks := range firstThroughWorks {
		if _, listed := firstListed[itemID]; !listed {
			byItem[itemID] = append(byItem[itemID], artistProposals(itemID, "", snapshots, throughWorks)...)
		}
	}
	for itemID, at := range firstPlayed {
		byItem[itemID] = append(byItem[itemID], trackProposals(itemID, at)...)
	}
	var proposals []rule.Proposal
	for _, itemID := range slices.Sorted(maps.Keys(byItem)) {
		proposals = append(proposals, byItem[itemID]...)
	}
	return proposals
}

func (known identities) artistsIn(list topList[string]) []int64 {
	var itemIDs []int64
	for _, entry := range list.entries {
		if entry == nil {
			continue
		}
		if itemID, isKnown := known.artists[*entry]; isKnown {
			itemIDs = append(itemIDs, itemID)
		}
	}
	return itemIDs
}

func artistSnapshots(r records) []artistSnapshot {
	atByDay := map[string]string{}
	for _, c := range r.checked {
		atByDay[c.day] = earlier(atByDay[c.day], atSecond(c.at))
	}
	var shortTerm []topList[string]
	for _, list := range inListOrder(r.artistLists) {
		if list.timeRange == ShortTerm {
			shortTerm = append(shortTerm, list)
			atByDay[list.day] = earlier(atByDay[list.day], atSecond(list.at))
		}
	}
	snapshots := make([]artistSnapshot, 0, len(atByDay))
	current := map[int64]struct{}{}
	next := 0
	for _, day := range slices.Sorted(maps.Keys(atByDay)) {
		for next < len(shortTerm) && shortTerm[next].day <= day {
			current = map[int64]struct{}{}
			for _, itemID := range r.items.artistsIn(shortTerm[next]) {
				current[itemID] = struct{}{}
			}
			next++
		}
		snapshots = append(snapshots, artistSnapshot{at: atByDay[day], shortTerm: current})
	}
	return snapshots
}

func mainReleasesOf(releases []release, firstPlayed map[int64]string) map[int64]string {
	bestRank := map[int64]int{}
	for _, r := range releases {
		rank := slices.Index(mainReleaseTypes, r.albumType)
		if _, played := firstPlayed[r.trackID]; !played || rank < 0 {
			continue
		}
		if best, seen := bestRank[r.trackID]; !seen || rank < best {
			bestRank[r.trackID] = rank
		}
	}
	main := map[int64]string{}
	for _, r := range releases {
		if best, ranked := bestRank[r.trackID]; ranked && slices.Index(mainReleaseTypes, r.albumType) == best {
			main[r.albumID] = earlier(main[r.albumID], firstPlayed[r.trackID])
		}
	}
	return main
}

var extraVersionMark = regexp.MustCompile(`(?i)(?: - |[(\[])[^)\]]*\b(?:re-?mix|mix|bonus|demo|live|instrumental|commentary|acoustic|edit|version|session|rehearsal|karaoke|a cappella)\b`)

func isExtraVersion(t editionTrack) bool {
	return extraVersionMark.MatchString(t.title)
}

func tracksThatCount(e edition) []editionTrack {
	long := slices.DeleteFunc(slices.Clone(e.tracks), func(t editionTrack) bool { return t.seconds < shortestHeardTrackSeconds })
	kept := slices.DeleteFunc(slices.Clone(long), isExtraVersion)
	if len(kept) == 0 {
		return long
	}
	return kept
}

type wholeListening struct {
	unheard    int64
	backToBack int64
}

func wholeListeningOf(editions []edition, r records, markedListened []int64) map[int64]wholeListening {
	marked := map[int64]struct{}{}
	for _, itemID := range markedListened {
		marked[itemID] = struct{}{}
	}
	plays := map[int64]int64{}
	for _, p := range r.plays {
		if itemID, known := r.items.tracks[p.track]; known {
			plays[itemID]++
		}
	}
	of := func(e edition) wholeListening {
		var listening wholeListening
		fewestPlays := int64(math.MaxInt64)
		for _, t := range tracksThatCount(e) {
			itemID, known := r.items.tracks[t.spotifyID]
			_, isMarked := marked[itemID]
			switch {
			case known && isMarked:
			case known && plays[itemID] > 0:
				fewestPlays = min(fewestPlays, plays[itemID])
			default:
				listening.unheard++
			}
		}
		if listening.unheard == 0 && fewestPlays != math.MaxInt64 {
			listening.backToBack = fewestPlays
		}
		return listening
	}
	best := map[int64]wholeListening{}
	for _, e := range editions {
		listening := of(e)
		known, seen := best[e.albumID]
		if !seen {
			best[e.albumID] = listening
			continue
		}
		best[e.albumID] = wholeListening{unheard: min(known.unheard, listening.unheard), backToBack: max(known.backToBack, listening.backToBack)}
	}
	return best
}

func wholeListeningMeasures(editions []edition, r records, markedListened []int64) []rule.Measure {
	var measures []rule.Measure
	for albumID, listening := range wholeListeningOf(editions, r, markedListened) {
		if listening.unheard > 0 {
			measures = append(measures, rule.Measure{ItemID: albumID, Field: kind.FieldUnheardTracks, Value: listening.unheard})
		}
		if listening.backToBack > 0 {
			measures = append(measures, rule.Measure{ItemID: albumID, Field: kind.FieldBackToBackPlays, Value: listening.backToBack})
		}
	}
	slices.SortFunc(measures, inMeasureOrder)
	return measures
}

func albumProposals(itemID int64, album heardTimes) []rule.Proposal {
	var proposals []rule.Proposal
	if album.firstSaved != "" || album.firstMain != "" {
		proposals = append(proposals, rule.Proposal{ItemID: itemID, Rule: RuleAlbum, Subject: rule.SubjectEntry, Value: rule.EntryLogged, Strength: rule.Applying})
	}
	switch {
	case album.firstHeard != "":
		proposals = append(proposals, applyingStatus(itemID, RuleAlbum, kind.Listened, album.firstHeard))
	case album.firstSaved != "":
		proposals = append(proposals, applyingStatus(itemID, RuleAlbum, kind.Want, album.firstSaved))
	}
	return proposals
}

func trackProposals(itemID int64, firstPlayed string) []rule.Proposal {
	logged := rule.Proposal{ItemID: itemID, Rule: RuleTrack, Subject: rule.SubjectEntry, Value: rule.EntryLogged, Strength: rule.Applying}
	return []rule.Proposal{logged, applyingStatus(itemID, RuleTrack, kind.Listened, firstPlayed)}
}

func artistProposals(itemID int64, firstListed string, snapshots []artistSnapshot, firstThroughWorks string) []rule.Proposal {
	if firstListed == "" && firstThroughWorks == "" {
		return nil
	}
	logged := rule.Proposal{ItemID: itemID, Rule: RuleArtist, Subject: rule.SubjectEntry, Value: rule.EntryLogged, Strength: rule.Applying}
	return []rule.Proposal{logged, artistStatus(itemID, firstListed, snapshots, firstThroughWorks)}
}

func artistStatus(itemID int64, firstListed string, snapshots []artistSnapshot, firstThroughWorks string) rule.Proposal {
	inSnapshot := func(i int) bool {
		_, in := snapshots[i].shortTerm[itemID]
		return in
	}
	newest := len(snapshots) - 1
	if newest >= 0 && inSnapshot(newest) {
		runStart := newest
		for runStart > 0 && inSnapshot(runStart-1) {
			runStart--
		}
		return applyingStatus(itemID, RuleArtist, kind.Listening, snapshots[runStart].at)
	}
	for i := newest; i >= 0; i-- {
		if inSnapshot(i) {
			return applyingStatus(itemID, RuleArtist, kind.Listened, snapshots[i+1].at)
		}
	}
	return applyingStatus(itemID, RuleArtist, kind.Listened, earlier(firstListed, firstThroughWorks))
}

func applyingStatus(itemID int64, ruleName, status, at string) rule.Proposal {
	return rule.Proposal{ItemID: itemID, Rule: ruleName, Subject: rule.SubjectStatus, Value: status, Strength: rule.Applying, ChangedAt: at}
}

func earlier(a, b string) string {
	if a == "" || (b != "" && b < a) {
		return b
	}
	return a
}

func atSecond(at string) string {
	t, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return rule.Normalized(at)
	}
	return t.UTC().Format(secondLayout)
}

func loadAndPropose(ctx context.Context, q record.Queryer) ([]rule.Proposal, error) {
	r, err := loadRecords(ctx, q)
	if err != nil {
		return nil, err
	}
	links, err := mainArtistsOfSaved(ctx, q)
	if err != nil {
		return nil, err
	}
	releases, err := releasesOfTracks(ctx, q)
	if err != nil {
		return nil, err
	}
	return propose(r, links, releases), nil
}

func editionsOfAlbums(ctx context.Context, q record.Queryer) ([]edition, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT ai.item_id, ai.external_id, json_extract(t.value, '$.spotify_id'), coalesce(json_extract(t.value, '$.title'), ''), coalesce(json_extract(t.value, '$.duration'), ?)
		FROM item_identity ai
		JOIN record_reading r ON r.source = ai.source AND r.external_id = ai.external_id
		JOIN json_each(r.reading, '$.tracklist') t
		WHERE ai.source = ?
		ORDER BY ai.item_id, ai.external_id, t.key`, shortestHeardTrackSeconds, record.SourceSpotifyAlbum)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	editions := []edition{}
	var lastEdition string
	for rows.Next() {
		var albumID int64
		var editionID string
		var track editionTrack
		if err := rows.Scan(&albumID, &editionID, &track.spotifyID, &track.title, &track.seconds); err != nil {
			return nil, err
		}
		if editionID != lastEdition || len(editions) == 0 {
			editions = append(editions, edition{albumID: albumID})
			lastEdition = editionID
		}
		last := &editions[len(editions)-1]
		last.tracks = append(last.tracks, track)
	}
	return editions, rows.Err()
}

func releasesOfTracks(ctx context.Context, q record.Queryer) ([]release, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT p.part_id, p.whole_id, coalesce(json_extract(c.data, '$.album_type'), '') FROM part p
		JOIN claim c ON c.item_id = p.whole_id AND c.source = ?
		ORDER BY p.part_id, p.whole_id`, record.SourceSpotifyAlbum)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	releases := []release{}
	for rows.Next() {
		var r release
		if err := rows.Scan(&r.trackID, &r.albumID, &r.albumType); err != nil {
			return nil, err
		}
		releases = append(releases, r)
	}
	return releases, rows.Err()
}

func mainArtistsOfSaved(ctx context.Context, q record.Queryer) ([]mainArtist, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT DISTINCT from_id, to_id FROM relation
		WHERE type = ? AND from_id IN (SELECT item_id FROM observation WHERE source = ? AND signal = ?)
		ORDER BY from_id, to_id`,
		kind.LinkBy, ObservationSource, record.SignalSaved)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	links := []mainArtist{}
	for rows.Next() {
		var link mainArtist
		if err := rows.Scan(&link.albumID, &link.artistID); err != nil {
			return nil, err
		}
		links = append(links, link)
	}
	return links, rows.Err()
}

const (
	pointsPerPlay   = 0.1
	wholePercentile = 100
)

const playHalfLife = 365 * 24 * time.Hour

func playedAt(at string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339, at)
	return t, err == nil
}

func latestPlay(plays []play) time.Time {
	latest := time.Time{}
	for _, p := range plays {
		if t, ok := playedAt(p.at); ok && t.After(latest) {
			latest = t
		}
	}
	return latest
}

func fadedSince(at string, latest time.Time) float64 {
	t, ok := playedAt(at)
	if !ok {
		return 1
	}
	return math.Pow(0.5, latest.Sub(t).Hours()/playHalfLife.Hours())
}

var rangeFactors = map[TimeRange]float64{LongTerm: 3, MediumTerm: 2, ShortTerm: 1}

func measure(ctx context.Context, q record.Queryer) ([]rule.Measure, error) {
	r, err := loadRecords(ctx, q)
	if err != nil {
		return nil, err
	}
	mainArtists, err := mainArtistsOfEveryAlbum(ctx, q)
	if err != nil {
		return nil, err
	}
	editions, err := editionsOfAlbums(ctx, q)
	if err != nil {
		return nil, err
	}
	markedListened, err := tracksApMarkedListened(ctx, q)
	if err != nil {
		return nil, err
	}
	albums, artists := weights(r, mainArtists)
	measures := slices.Concat(trackMeasures(r), albumMeasures(r), artistMeasures(r), wholeListeningMeasures(editions, r, markedListened))
	for _, weighing := range []struct {
		kind    string
		weights map[int64]float64
	}{{kind.Album, albums}, {kind.Artist, artists}} {
		logged, err := loggedNotDismissed(ctx, q, weighing.kind)
		if err != nil {
			return nil, err
		}
		for id, listening := range percentiles(logged, weighing.weights) {
			measures = append(measures, rule.Measure{ItemID: id, Field: kind.FieldListening, Value: listening})
		}
	}
	slices.SortFunc(measures, inMeasureOrder)
	return measures, nil
}

func inMeasureOrder(a, b rule.Measure) int {
	return cmp.Or(cmp.Compare(a.ItemID, b.ItemID), cmp.Compare(a.Field, b.Field))
}

func weights(r records, mainArtists []mainArtist) (albums, artists map[int64]float64) {
	albums = map[int64]float64{}
	for _, weighted := range weightedLists(r.trackLists, r.checked) {
		factor := rangeFactors[weighted.list.timeRange] * float64(weighted.checkedDays)
		summedPlaces(weighted.list, func(entry topTrackEntry, points float64) {
			if itemID, known := r.items.albums[entry.Album]; known {
				albums[itemID] += factor * points
			}
		})
	}
	latest := latestPlay(r.plays)
	for _, p := range r.plays {
		if itemID, known := r.items.albums[p.album]; known {
			albums[itemID] += pointsPerPlay * fadedSince(p.at, latest)
		}
	}
	artists = map[int64]float64{}
	for _, weighted := range weightedLists(r.artistLists, r.checked) {
		factor := rangeFactors[weighted.list.timeRange] * float64(weighted.checkedDays)
		summedPlaces(weighted.list, func(entry string, points float64) {
			if itemID, known := r.items.artists[entry]; known {
				artists[itemID] += factor * points
			}
		})
	}
	for _, link := range mainArtists {
		artists[link.artistID] += albums[link.albumID]
	}
	return albums, artists
}

func trackMeasures(r records) []rule.Measure {
	plays := map[int64]int64{}
	for _, p := range r.plays {
		if itemID, known := r.items.tracks[p.track]; known {
			plays[itemID]++
		}
	}
	allTimeRanks := map[int64]int64{}
	for _, list := range newestList(r.trackLists, LongTerm) {
		for i, entry := range list.entries[:min(len(list.entries), SummedPlaces)] {
			if entry == nil {
				continue
			}
			itemID, known := r.items.tracks[entry.Track]
			if _, ranked := allTimeRanks[itemID]; known && !ranked {
				allTimeRanks[itemID] = int64(i + 1)
			}
		}
	}
	var measures []rule.Measure
	for itemID, count := range plays {
		measures = append(measures, rule.Measure{ItemID: itemID, Field: kind.FieldPlays, Value: count})
	}
	for itemID, place := range allTimeRanks {
		measures = append(measures, rule.Measure{ItemID: itemID, Field: kind.FieldAllTimeRank, Value: place})
	}
	slices.SortFunc(measures, inMeasureOrder)
	return measures
}

func albumMeasures(r records) []rule.Measure {
	plays := map[int64]int64{}
	for _, p := range r.plays {
		if itemID, known := r.items.albums[p.album]; known {
			plays[itemID]++
		}
	}
	var measures []rule.Measure
	for itemID, count := range plays {
		measures = append(measures, rule.Measure{ItemID: itemID, Field: kind.FieldPlays, Value: count})
	}
	slices.SortFunc(measures, inMeasureOrder)
	return measures
}

func artistMeasures(r records) []rule.Measure {
	creditedOn := map[int64][]int64{}
	for _, c := range r.credits {
		creditedOn[c.trackID] = append(creditedOn[c.trackID], c.artistID)
	}
	plays := map[int64]int64{}
	for _, p := range r.plays {
		if trackID, known := r.items.tracks[p.track]; known {
			for _, artistID := range creditedOn[trackID] {
				plays[artistID]++
			}
		}
	}
	var measures []rule.Measure
	for itemID, count := range plays {
		measures = append(measures, rule.Measure{ItemID: itemID, Field: kind.FieldPlays, Value: count})
	}
	slices.SortFunc(measures, inMeasureOrder)
	return measures
}

func creditsOfTracks(ctx context.Context, q record.Queryer) ([]credit, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT DISTINCT r.from_id, r.to_id FROM relation r
		JOIN item track ON track.id = r.from_id AND track.kind = ?
		WHERE r.type IN (?, ?)
		  AND NOT EXISTS (SELECT 1 FROM item_identity a WHERE a.item_id = r.to_id AND a.source = ? AND a.external_id = ?)
		ORDER BY r.from_id, r.to_id`,
		kind.Track, kind.LinkBy, kind.LinkWith, record.SourceSpotifyArtist, kind.VariousArtists)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	credits := []credit{}
	for rows.Next() {
		var c credit
		if err := rows.Scan(&c.trackID, &c.artistID); err != nil {
			return nil, err
		}
		credits = append(credits, c)
	}
	return credits, rows.Err()
}

func percentiles(ids []int64, weights map[int64]float64) map[int64]int64 {
	sorted := make([]float64, 0, len(ids))
	for _, id := range ids {
		sorted = append(sorted, weights[id])
	}
	slices.Sort(sorted)
	out := make(map[int64]int64, len(ids))
	for _, id := range ids {
		if len(ids) == 1 {
			out[id] = wholePercentile
			continue
		}
		below, _ := slices.BinarySearch(sorted, weights[id])
		out[id] = int64(math.Round(wholePercentile * float64(below) / float64(len(ids)-1)))
	}
	return out
}

func mainArtistsOfEveryAlbum(ctx context.Context, q record.Queryer) ([]mainArtist, error) {
	rows, err := q.QueryContext(ctx, `SELECT from_id, to_id FROM relation WHERE type = ? ORDER BY from_id, to_id`, kind.LinkBy)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	links := []mainArtist{}
	for rows.Next() {
		var link mainArtist
		if err := rows.Scan(&link.albumID, &link.artistID); err != nil {
			return nil, err
		}
		links = append(links, link)
	}
	return links, rows.Err()
}

func tracksApMarkedListened(ctx context.Context, q record.Queryer) ([]int64, error) {
	return itemIDsOf(ctx, q, `
		SELECT c.item_id FROM status_choice c JOIN item i ON i.id = c.item_id
		WHERE i.kind = ? AND c.status = ? ORDER BY c.item_id`, kind.Track, kind.Listened)
}

func loggedNotDismissed(ctx context.Context, q record.Queryer, kindName string) ([]int64, error) {
	return itemIDsOf(ctx, q, `
		SELECT e.item_id FROM shown_entry e JOIN item i ON i.id = e.item_id
		WHERE i.kind = ? ORDER BY e.item_id`, kindName)
}

func itemIDsOf(ctx context.Context, q record.Queryer, query string, args ...any) ([]int64, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
