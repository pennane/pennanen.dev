package spotify

import (
	"cmp"
	"context"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/rule"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/timeline"
)

const (
	RuleArtist = "spotify-artist"
	RuleAlbum  = "spotify-album"
	RuleTrack  = "spotify-track"
)

const secondLayout = "2006-01-02T15:04:05Z"

var Proposer = rule.Proposer{Source: record.SourceSpotify, Propose: loadAndPropose, Prepare: prepare}

type mainArtist struct {
	albumID  int64
	artistID int64
}

type creditRole int

const (
	leadingArtist creditRole = iota
	featuredArtist
)

var creditRoles = map[string]creditRole{kind.LinkBy: leadingArtist, kind.LinkWith: featuredArtist}

type credit struct {
	trackID  int64
	artistID int64
	role     creditRole
}

func leadingArtistsOnTracks(credits []credit) map[int64][]int64 {
	led := map[int64][]int64{}
	for _, c := range credits {
		if c.role == leadingArtist {
			led[c.trackID] = append(led[c.trackID], c.artistID)
		}
	}
	return led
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
	heardShare int64
	backToBack int64
}

func songOf(trackTitle string) string {
	return strings.ToLower(reading.ReleaseTitle(trackTitle))
}

type titleOnAlbum struct {
	albumID int64
	title   string
}

type playedAs struct {
	album string
	track string
	song  string
}

type songMarking int

const (
	heardByPlays songMarking = iota
	markedListenedByAp
)

type countedSong struct {
	tallies []int64
	marking songMarking
}

func (c countedSong) count(tallies map[int64]float64) float64 {
	var count float64
	for _, tally := range c.tallies {
		count += tallies[tally]
	}
	return count
}

type editionSongs struct {
	albumID int64
	songs   []countedSong
}

type songTallies struct {
	editions  []editionSongs
	plays     []play
	playAs    []int32
	tallyOfAs []int64
}

const untallied = -1

type songTallying struct {
	items     identities
	marked    map[int64]struct{}
	byTrack   map[string][]int32
	byTitle   map[titleOnAlbum][]int32
	playedAs  []playedAs
	nextTally int64
	tallies   songTallies
}

func newSongTallying(r records, markedListened []int64) *songTallying {
	s := &songTallying{
		items:   r.items,
		marked:  map[int64]struct{}{},
		byTrack: map[string][]int32{},
		byTitle: map[titleOnAlbum][]int32{},
		tallies: songTallies{plays: r.plays, playAs: make([]int32, len(r.plays))},
	}
	for _, itemID := range markedListened {
		s.marked[itemID] = struct{}{}
	}
	asOf := map[playedAs]int32{}
	for i, p := range r.plays {
		as := playedAs{album: p.album, track: p.track}
		albumID, known := r.items.albums[p.album]
		if known && p.title != "" {
			as.song = songOf(p.title)
		}
		index, seen := asOf[as]
		if !seen {
			index = int32(len(s.playedAs))
			asOf[as] = index
			s.playedAs = append(s.playedAs, as)
			s.tallies.tallyOfAs = append(s.tallies.tallyOfAs, untallied)
			s.byTrack[as.track] = append(s.byTrack[as.track], index)
			if as.song != "" {
				key := titleOnAlbum{albumID, as.song}
				s.byTitle[key] = append(s.byTitle[key], index)
			}
		}
		s.tallies.playAs[i] = index
	}
	return s
}

func (s *songTallying) tally(as int32) int64 {
	if id := s.tallies.tallyOfAs[as]; id != untallied {
		return id
	}
	id := s.nextTally
	s.nextTally++
	s.tallies.tallyOfAs[as] = id
	return id
}

func (s *songTallying) add(e edition) {
	ownTracks := map[string]struct{}{}
	for _, t := range e.tracks {
		ownTracks[t.spotifyID] = struct{}{}
	}
	var songs []countedSong
	for _, t := range tracksThatCount(e) {
		song := countedSong{marking: heardByPlays}
		if itemID, known := s.items.tracks[t.spotifyID]; known {
			if _, isMarked := s.marked[itemID]; isMarked {
				song.marking = markedListenedByAp
			}
		}
		for _, as := range s.byTrack[t.spotifyID] {
			song.tallies = append(song.tallies, s.tally(as))
		}
		if t.title != "" {
			for _, as := range s.byTitle[titleOnAlbum{e.albumID, songOf(t.title)}] {
				if _, onThisEdition := ownTracks[s.playedAs[as].track]; !onThisEdition {
					song.tallies = append(song.tallies, s.tally(as))
				}
			}
		}
		songs = append(songs, song)
	}
	if len(songs) > 0 {
		s.tallies.editions = append(s.tallies.editions, editionSongs{albumID: e.albumID, songs: songs})
	}
}

func songTalliesOf(editions []edition, r records, markedListened []int64) songTallies {
	tallying := newSongTallying(r, markedListened)
	for _, e := range editions {
		tallying.add(e)
	}
	return tallying.tallies
}

func (t songTallies) eachTallied(each func(tally int64, p play)) {
	for i, p := range t.plays {
		if tally := t.tallyOfAs[t.playAs[i]]; tally != untallied {
			each(tally, p)
		}
	}
}

func (t songTallies) weighed(weigh func(at string) float64) map[int64]float64 {
	sums := map[int64]float64{}
	t.eachTallied(func(tally int64, p play) { sums[tally] += weigh(p.at) })
	return sums
}

func tracksReachingFullListens(tracks int) int {
	return int((int64(tracks)*kind.HeardThroughShare + kind.Thousandths - 1) / kind.Thousandths)
}

func (t songTallies) fullListens(tallies map[int64]float64) map[int64]float64 {
	best := map[int64]float64{}
	for _, e := range t.editions {
		var counts []float64
		songs := 0
		for _, song := range e.songs {
			if song.marking == markedListenedByAp {
				continue
			}
			songs++
			if count := song.count(tallies); count > 0 {
				counts = append(counts, count)
			}
		}
		reaching := tracksReachingFullListens(songs)
		if songs == 0 || len(counts) < reaching {
			continue
		}
		slices.Sort(counts)
		best[e.albumID] = max(best[e.albumID], counts[len(counts)-reaching])
	}
	return best
}

func everyPlay(string) float64 { return 1 }

func (t songTallies) wholeListening() map[int64]wholeListening {
	plays := t.weighed(everyPlay)
	best := map[int64]wholeListening{}
	for _, e := range t.editions {
		var listening wholeListening
		var heard int64
		fewestPlays := int64(math.MaxInt64)
		for _, song := range e.songs {
			played := int64(song.count(plays))
			switch {
			case song.marking == markedListenedByAp:
				heard++
			case played > 0:
				heard++
				fewestPlays = min(fewestPlays, played)
			default:
				listening.unheard++
			}
		}
		listening.heardShare = heard * kind.Thousandths / int64(len(e.songs))
		if listening.heardShare >= kind.HeardThroughShare && fewestPlays != math.MaxInt64 {
			listening.backToBack = fewestPlays
		}
		known, seen := best[e.albumID]
		if !seen {
			best[e.albumID] = listening
			continue
		}
		best[e.albumID] = wholeListening{
			unheard:    min(known.unheard, listening.unheard),
			heardShare: max(known.heardShare, listening.heardShare),
			backToBack: max(known.backToBack, listening.backToBack),
		}
	}
	return best
}

func wholeListeningMeasures(albums songTallies) []rule.Measure {
	var measures []rule.Measure
	for albumID, listening := range albums.wholeListening() {
		measures = append(measures, rule.Measure{ItemID: albumID, Field: kind.FieldHeardShare, Value: listening.heardShare})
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

func eachEditionOfAlbums(ctx context.Context, q record.Queryer, add func(edition)) error {
	rows, err := q.QueryContext(ctx, `
		SELECT ai.item_id, ai.external_id, json_extract(t.value, '$.spotify_id'), coalesce(json_extract(t.value, '$.title'), ''), coalesce(json_extract(t.value, '$.duration'), ?)
		FROM item_identity ai
		JOIN record_reading r ON r.source = ai.source AND r.external_id = ai.external_id
		JOIN json_each(r.reading, '$.tracklist') t
		WHERE ai.source = ?
		ORDER BY ai.item_id, ai.external_id, t.key`, shortestHeardTrackSeconds, record.SourceSpotifyAlbum)
	if err != nil {
		return err
	}
	defer rows.Close()
	var current edition
	var currentID string
	for rows.Next() {
		var albumID int64
		var editionID string
		var track editionTrack
		if err := rows.Scan(&albumID, &editionID, &track.spotifyID, &track.title, &track.seconds); err != nil {
			return err
		}
		if editionID != currentID || current.tracks == nil {
			if current.tracks != nil {
				add(current)
			}
			current = edition{albumID: albumID}
			currentID = editionID
		}
		current.tracks = append(current.tracks, track)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if current.tracks != nil {
		add(current)
	}
	return nil
}

func songTalliesFrom(ctx context.Context, q record.Queryer, r records) (songTallies, error) {
	markedListened, err := tracksApMarkedListened(ctx, q)
	if err != nil {
		return songTallies{}, err
	}
	tallying := newSongTallying(r, markedListened)
	if err := eachEditionOfAlbums(ctx, q, tallying.add); err != nil {
		return songTallies{}, err
	}
	return tallying.tallies, nil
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

func faded(at, now time.Time, halfLife time.Duration) float64 {
	age := max(now.Sub(at), 0)
	return math.Pow(0.5, age.Hours()/halfLife.Hours())
}

func playedAt(at string, now time.Time) time.Time {
	played, err := time.Parse(time.RFC3339, at)
	if err != nil || played.After(now) {
		return now
	}
	return played
}

func everyPlayAt(r records, now time.Time) []time.Time {
	every := make([]time.Time, 0, len(r.plays))
	for _, p := range r.plays {
		every = append(every, playedAt(p.at, now))
	}
	return every
}

func artistPlays(r records, now time.Time) timeline.Listening {
	credits := 0
	forArtistPlays(r, func(play, int64) { credits++ }, anyPlay)
	artists := make([]timeline.Play, 0, credits)
	forArtistPlays(r, func(p play, artistID int64) {
		artists = append(artists, timeline.Play{Tally: artistID, At: playedAt(p.at, now), Plays: 1})
	}, anyPlay)
	return timeline.Listening{Plays: inTimeOrder(artists), Scores: timeline.TalliedByItem}
}

func scoreTimelines(ctx context.Context, w rule.Weighing, r records, albums songTallies) (rule.TimelineScores, error) {
	scoring, err := w.TimelineScoring(ctx, everyPlayAt(r, w.Now))
	if err != nil {
		return nil, err
	}
	scoring.Score(kind.Artist, func() timeline.Listening { return artistPlays(r, w.Now) })
	scoring.Score(kind.Album, func() timeline.Listening { return albumSongPlays(albums, w.Now) })
	return scoring.Scored(), nil
}

func albumSongPlays(t songTallies, now time.Time) timeline.Listening {
	tallied := 0
	t.eachTallied(func(int64, play) { tallied++ })
	plays := make([]timeline.Play, 0, tallied)
	t.eachTallied(func(tally int64, p play) {
		plays = append(plays, timeline.Play{Tally: tally, At: playedAt(p.at, now), Plays: 1})
	})
	return timeline.Listening{Plays: inTimeOrder(plays), Scores: t.fullListens}
}

func inTimeOrder(plays []timeline.Play) []timeline.Play {
	slices.SortStableFunc(plays, func(a, b timeline.Play) int { return a.At.Compare(b.At) })
	return plays
}

func anyPlay(play) {}

func forArtistPlays(r records, credited func(p play, artistID int64), played func(p play)) {
	creditedOn := leadingArtistsOnTracks(r.credits)
	for _, p := range r.plays {
		played(p)
		if trackID, known := r.items.tracks[p.track]; known {
			for _, artistID := range creditedOn[trackID] {
				credited(p, artistID)
			}
		}
	}
}

func prepare(ctx context.Context, q record.Queryer, w rule.Weighing) (rule.Prepared, error) {
	r, err := loadRecords(ctx, q)
	if err != nil {
		return rule.Prepared{}, err
	}
	albums, err := songTalliesFrom(ctx, q, r)
	if err != nil {
		return rule.Prepared{}, err
	}
	timelines, err := scoreTimelines(ctx, w, r, albums)
	if err != nil {
		return rule.Prepared{}, err
	}
	measures := measuresOf(r, albums, w)
	links, err := mainArtistsOfSaved(ctx, q)
	if err != nil {
		return rule.Prepared{}, err
	}
	releases, err := releasesOfTracks(ctx, q)
	if err != nil {
		return rule.Prepared{}, err
	}
	return rule.Prepared{Proposals: propose(r, links, releases), Measures: measures, Timelines: timelines}, nil
}

func measuresOf(r records, albums songTallies, w rule.Weighing) []rule.Measure {
	measures := slices.Concat(trackMeasures(r), albumMeasures(r), artistMeasures(r), wholeListeningMeasures(albums), listeningMeasures(r, albums, w), listensMeasures(r, albums, w.Now))
	slices.SortFunc(measures, inMeasureOrder)
	return measures
}

func listeningMeasures(r records, albums songTallies, w rule.Weighing) []rule.Measure {
	scores := map[int64]float64{}
	if halfLife, weighed := w.HalfLives[kind.Artist]; weighed {
		forArtistPlays(r, func(p play, artistID int64) {
			scores[artistID] += faded(playedAt(p.at, w.Now), w.Now, halfLife)
		}, anyPlay)
	}
	if halfLife, weighed := w.HalfLives[kind.Album]; weighed {
		maps.Copy(scores, albums.fullListens(albums.weighed(func(at string) float64 {
			return faded(playedAt(at, w.Now), w.Now, halfLife)
		})))
	}
	var measures []rule.Measure
	for itemID, score := range scores {
		if value := inThousandths(score); value > 0 {
			measures = append(measures, rule.Measure{ItemID: itemID, Field: kind.FieldListening, Value: value})
		}
	}
	slices.SortFunc(measures, inMeasureOrder)
	return measures
}

func isRecent(at string, recentSince time.Time) bool {
	played, err := time.Parse(time.RFC3339, at)
	return err != nil || !played.Before(recentSince)
}

func listensMeasures(r records, albums songTallies, now time.Time) []rule.Measure {
	recentSince := now.AddDate(0, 0, -kind.RecentListeningDays)
	recentPlay := func(at string) float64 {
		if isRecent(at, recentSince) {
			return 1
		}
		return 0
	}
	total := albums.fullListens(albums.weighed(everyPlay))
	recent := albums.fullListens(albums.weighed(recentPlay))
	forArtistPlays(r, func(p play, artistID int64) {
		total[artistID]++
		recent[artistID] += recentPlay(p.at)
	}, anyPlay)
	var measures []rule.Measure
	for itemID, count := range total {
		if value := inThousandths(count); value > 0 {
			measures = append(measures, rule.Measure{ItemID: itemID, Field: kind.FieldListens, Value: value})
		}
	}
	for itemID, count := range recent {
		if value := inThousandths(count); value > 0 {
			measures = append(measures, rule.Measure{ItemID: itemID, Field: kind.FieldRecentListens, Value: value})
		}
	}
	slices.SortFunc(measures, inMeasureOrder)
	return measures
}

func inThousandths(value float64) int64 {
	return int64(math.Round(value * float64(kind.Thousandths)))
}

func inMeasureOrder(a, b rule.Measure) int {
	return cmp.Or(cmp.Compare(a.ItemID, b.ItemID), cmp.Compare(a.Field, b.Field))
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
	plays := map[int64]int64{}
	forArtistPlays(r, func(_ play, artistID int64) { plays[artistID]++ }, anyPlay)
	var measures []rule.Measure
	for itemID, count := range plays {
		measures = append(measures, rule.Measure{ItemID: itemID, Field: kind.FieldPlays, Value: count})
	}
	slices.SortFunc(measures, inMeasureOrder)
	return measures
}

func creditsOfTracks(ctx context.Context, q record.Queryer) ([]credit, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT DISTINCT r.from_id, r.to_id, r.type FROM relation r
		JOIN item track ON track.id = r.from_id AND track.kind = ?
		WHERE r.type IN (?, ?)
		  AND NOT EXISTS (SELECT 1 FROM item_identity a WHERE a.item_id = r.to_id AND a.source = ? AND a.external_id = ?)
		ORDER BY r.from_id, r.to_id, r.type`,
		kind.Track, kind.LinkBy, kind.LinkWith, record.SourceSpotifyArtist, kind.VariousArtists)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	credits := []credit{}
	for rows.Next() {
		var c credit
		var linkType string
		if err := rows.Scan(&c.trackID, &c.artistID, &linkType); err != nil {
			return nil, err
		}
		c.role = creditRoles[linkType]
		credits = append(credits, c)
	}
	return credits, rows.Err()
}

func tracksApMarkedListened(ctx context.Context, q record.Queryer) ([]int64, error) {
	return itemIDsOf(ctx, q, `
		SELECT c.item_id FROM status_choice c JOIN item i ON i.id = c.item_id
		WHERE i.kind = ? AND c.status = ? ORDER BY c.item_id`, kind.Track, kind.Listened)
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
