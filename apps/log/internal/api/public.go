package api

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/verdict"
)

type PublicItem struct {
	Kind        string            `json:"kind"`
	Slug        string            `json:"slug"`
	Fields      map[string]any    `json:"fields"`
	Status      string            `json:"status"`
	Scores      map[string]string `json:"scores"`
	Rank        *PublicRank       `json:"rank,omitempty"`
	Order       int               `json:"order,omitempty"`
	Place       int               `json:"place,omitempty"`
	Tags        []string          `json:"tags"`
	Blurb       string            `json:"blurb"`
	TimeSpent   store.TimeSpent   `json:"timeSpent,omitempty"`
	UpdatedAt   string            `json:"updatedAt"`
	Prose       string            `json:"prose,omitempty"`
	ProseWords  int               `json:"proseWords"`
	Takes       []verdict.Take    `json:"takes"`
	Parts       *PublicParts      `json:"parts,omitempty"`
	PlayHistory *PlayHistory      `json:"playHistory,omitempty"`
	PartOf      *PublicWhole      `json:"partOf,omitempty"`
	By          []PublicWhole     `json:"by,omitempty"`
	Works       []PublicWorks     `json:"works,omitempty"`
	Pressings   []store.Pressing  `json:"pressings,omitempty"`
	Sleeve      *PublicSleeve     `json:"sleeve,omitempty"`
	Editions    []PublicEdition   `json:"editions,omitempty"`
	Versions    []PublicVersion   `json:"versions,omitempty"`
	Contents    []PublicContent   `json:"contents,omitempty"`
	AlsoIn      []PublicWhole     `json:"alsoIn,omitempty"`
}

type PublicVersion struct {
	Anchor string            `json:"anchor"`
	Fields map[string]any    `json:"fields"`
	Status string            `json:"status"`
	Scores map[string]string `json:"scores"`
	Rank   *PublicRank       `json:"rank,omitempty"`
	Blurb  string            `json:"blurb"`
	Prose  string            `json:"prose,omitempty"`
	Takes  []verdict.Take    `json:"takes"`
	Sleeve *PublicSleeve     `json:"sleeve,omitempty"`
}

type PublicContent struct {
	Title string `json:"title"`
	Slug  string `json:"slug,omitempty"`
}

type PublicEdition struct {
	Title     string                `json:"title"`
	Year      string                `json:"year,omitempty"`
	Tracks    int64                 `json:"tracks,omitempty"`
	Link      string                `json:"link"`
	Standing  store.EditionStanding `json:"standing"`
	Tracklist []PublicPart          `json:"tracklist"`
}

type PublicWorks struct {
	Kind  string       `json:"kind"`
	Title string       `json:"title"`
	Shown int          `json:"shown"`
	Items []PublicItem `json:"items"`
}

const worksListed = 1000

const (
	fieldDuration  = "duration"
	fieldAlbumType = "album_type"
)

type PublicWhole struct {
	Kind   string `json:"kind"`
	Slug   string `json:"slug,omitempty"`
	Anchor string `json:"anchor,omitempty"`
	Title  string `json:"title"`
}

type PublicParts struct {
	Title string       `json:"title"`
	Items []PublicPart `json:"items"`
}

type PublicPart struct {
	Kind        string            `json:"kind"`
	Slug        string            `json:"slug,omitempty"`
	Fields      map[string]any    `json:"fields"`
	Scores      map[string]string `json:"scores,omitempty"`
	PlayHistory *PlayHistory      `json:"playHistory,omitempty"`
}

type PublicRank struct {
	Place int `json:"place"`
	Of    int `json:"of"`
}

func (s *Server) publicRanks(r *http.Request, kindName string) (map[int64]PublicRank, error) {
	ranks := map[int64]PublicRank{}
	k, known := kind.Get(kindName)
	if !known {
		return ranks, nil
	}
	shows, err := s.entryRule(r)
	if err != nil {
		return nil, err
	}
	standings, err := s.Store.Standings(r.Context(), k)
	if err != nil {
		return nil, err
	}
	throughBooks, err := s.authorsShownThroughTheirBooks(r, k)
	if err != nil {
		return nil, err
	}
	shown := slices.DeleteFunc(standings, func(st store.Standing) bool {
		return st.Rank == 0 || !shows(k.Name, st.Status, st.Visibility) || !throughBooks(st.ItemID)
	})
	slices.SortFunc(shown, func(a, b store.Standing) int { return cmp.Compare(a.Rank, b.Rank) })
	for i, st := range shown {
		ranks[st.ItemID] = PublicRank{Place: i + 1, Of: len(shown)}
	}
	return ranks, nil
}

func withRank(item PublicItem, rank PublicRank, ranked bool) PublicItem {
	if ranked {
		item.Rank = &rank
	}
	return item
}

type PublicKind struct {
	Name      string              `json:"name"`
	Shown     int                 `json:"shown"`
	Untriaged int                 `json:"untriaged"`
	Timeline  *store.KindTimeline `json:"timeline,omitempty"`
	Genres    *store.ArtistGenres `json:"genres,omitempty"`
	ToRead    int                 `json:"toRead,omitempty"`
}

const withTimeline = "timeline"

const withGenres = "genres"

const withSeparator = ","

func (s *Server) publicKind(w http.ResponseWriter, r *http.Request) {
	k, known := kind.GetListed(r.PathValue("kind"))
	if !known {
		respond(w, 0, nil, store.ErrNotFound)
		return
	}
	shown, err := s.Store.CountPublic(r.Context(), k.Name, store.Listed)
	if err != nil {
		respond(w, 0, nil, err)
		return
	}
	untriaged, err := s.Store.CountUntriaged(r.Context(), k.Name)
	if err != nil {
		respond(w, 0, nil, err)
		return
	}
	asked := strings.Split(r.URL.Query().Get("with"), withSeparator)
	var listened *store.KindTimeline
	if slices.Contains(asked, withTimeline) {
		listened, err = s.Store.Timeline(r.Context(), k.Name)
		if err != nil {
			respond(w, 0, nil, err)
			return
		}
	}
	var genres *store.ArtistGenres
	if slices.Contains(asked, withGenres) && k.Name == kind.Artist {
		genres, err = s.Store.ArtistGenres(r.Context())
	}
	if err != nil {
		respond(w, 0, nil, err)
		return
	}
	toRead, err := s.countToRead(r, k)
	respond(w, http.StatusOK, PublicKind{Name: k.Name, Shown: shown, Untriaged: untriaged, Timeline: listened, Genres: genres, ToRead: toRead}, err)
}

type Presentation struct {
	Axes        store.Axes                        `json:"axes"`
	Kinds       map[string]store.KindSettings     `json:"kinds"`
	Fields      map[string][]kind.PublicField     `json:"fields"`
	Pictures    map[string][]kind.PictureField    `json:"pictures"`
	TagTitles   store.TagTitles                   `json:"tagTitles"`
	Readables   []kind.Readable                   `json:"readables"`
	KindOrder   store.KindOrder                   `json:"kindOrder"`
	BandWindows [kind.BandsWithFloors]kind.Window `json:"bandWindows"`
}

func picturesByKind() map[string][]kind.PictureField {
	pictures := map[string][]kind.PictureField{}
	for _, k := range kind.Listed() {
		pictures[k.Name] = k.Pictures()
	}
	return pictures
}

func publicFieldsByKind() map[string][]kind.PublicField {
	fields := map[string][]kind.PublicField{}
	for _, k := range kind.Listed() {
		fields[k.Name] = k.PublicFields()
	}
	return fields
}

func (s *Server) presentation(r *http.Request) (Presentation, error) {
	axes, err := s.Store.Axes(r.Context())
	if err != nil {
		return Presentation{}, err
	}
	kinds, err := s.Store.AllKindSettings(r.Context())
	if err != nil {
		return Presentation{}, err
	}
	titles, err := s.Store.TagTitles(r.Context())
	if err != nil {
		return Presentation{}, err
	}
	order, err := s.Store.KindOrder(r.Context())
	return Presentation{Axes: axes, Kinds: kinds, Fields: publicFieldsByKind(), Pictures: picturesByKind(), TagTitles: titles, Readables: kind.Readables(), KindOrder: order, BandWindows: kind.BandWindows}, err
}

func (s *Server) adminSettings(w http.ResponseWriter, r *http.Request) {
	presentation, err := s.presentation(r)
	respond(w, http.StatusOK, presentation, err)
}

func (s *Server) publicPresentation(w http.ResponseWriter, r *http.Request) {
	presentation, err := s.presentation(r)
	if err == nil {
		err = s.keepKindsWithSomethingPublic(r, &presentation)
	}
	respond(w, http.StatusOK, presentation, err)
}

func (s *Server) keepKindsWithSomethingPublic(r *http.Request, presentation *Presentation) error {
	withPublic, err := s.Store.KindsWithSomethingPublic(r.Context())
	if err != nil {
		return err
	}
	maps.DeleteFunc(presentation.Kinds, func(name string, _ store.KindSettings) bool {
		return !slices.Contains(withPublic, name)
	})
	return nil
}

type publicRule func(store.ItemView) bool

type entryRule func(kindName, status string, visibility store.Visibility) bool

func (s *Server) entryRule(r *http.Request) (entryRule, error) {
	kinds, err := s.Store.AllKindSettings(r.Context())
	if err != nil {
		return nil, err
	}
	return func(kindName, status string, visibility store.Visibility) bool {
		if store.StaysPrivate(kindName, status) {
			return false
		}
		switch visibility {
		case store.Public:
			return true
		case store.Auto:
			settings, known := kinds[kindName]
			return known && settings.Shows(status)
		default:
			return false
		}
	}, nil
}

func (s *Server) publicRule(r *http.Request) (publicRule, error) {
	listed := map[int64]struct{}{}
	for _, k := range kind.Listed() {
		ids, err := s.Store.PublicOrder(r.Context(), k.Name, store.Listed)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			listed[id] = struct{}{}
		}
	}
	return func(v store.ItemView) bool {
		_, on := listed[v.ID]
		return on
	}, nil
}

const mostPublicItems = 500

var publicAmong = map[string]store.Among{"": store.Listed, "listed": store.Listed, "tiered": store.Tiered}

func (s *Server) publicItems(w http.ResponseWriter, r *http.Request) {
	limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil || limit < 1 || limit > mostPublicItems {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("limit takes a number from 1 to %d", mostPublicItems))
		return
	}
	offset, err := strconv.Atoi(cmp.Or(r.URL.Query().Get("offset"), "0"))
	if err != nil || offset < 0 {
		writeError(w, http.StatusBadRequest, "offset takes a number from 0")
		return
	}
	among, found := publicAmong[r.URL.Query().Get("among")]
	if !found {
		writeError(w, http.StatusBadRequest, "among takes listed or tiered")
		return
	}
	kindName := r.URL.Query().Get("kind")
	shown, err := s.Store.PublicItems(r.Context(), kindName, among, limit, offset)
	if err != nil {
		respond(w, 0, nil, err)
		return
	}
	items, err := s.listedPublicItems(r, kindName, among, shown)
	if err != nil {
		respond(w, 0, nil, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) listedPublicItems(r *http.Request, kindName string, among store.Among, shown []store.ItemView) ([]PublicItem, error) {
	ranks, err := s.publicRanks(r, kindName)
	if err != nil {
		return nil, err
	}
	places, err := s.publicPlaces(r, kindName, among, ranks)
	if err != nil {
		return nil, err
	}
	addresses, err := s.bookAddressesOf(r, shown)
	if err != nil {
		return nil, err
	}
	items := make([]PublicItem, 0, len(shown))
	for _, v := range shown {
		rank, ranked := ranks[v.ID]
		item := withRank(publicItem(v), rank, ranked)
		item.Slug = addresses.slugOf(v)
		item.Order = places[v.ID]
		item.Place = numberCellOf(kindName, places[v.ID], item.Rank)
		if photoIsTheirPicture(v.Kind) {
			item.Sleeve = publicSleeveOf(v.Sleeve)
		}
		items = append(items, item)
	}
	return items, nil
}

func numberCellOf(kindName string, place int, rank *PublicRank) int {
	if k, known := kind.Get(kindName); known && k.Leading == kind.MostMeasuredLeads {
		return place
	}
	if rank == nil {
		return 0
	}
	return rank.Place
}

func (s *Server) publicItem(w http.ResponseWriter, r *http.Request) {
	if r.PathValue("kind") == kind.Book {
		s.publicBook(w, r)
		return
	}
	isPublic, err := s.publicRule(r)
	if err != nil {
		respond(w, 0, nil, err)
		return
	}
	view, err := s.Store.GetItemBySlug(r.Context(), r.PathValue("kind"), r.PathValue("slug"))
	if err == nil && !isPublic(view) {
		err = store.ErrNotFound
	}
	if err != nil {
		respond(w, 0, nil, err)
		return
	}
	ranks, err := s.publicRanks(r, view.Kind)
	if err != nil {
		respond(w, 0, nil, err)
		return
	}
	rank, ranked := ranks[view.ID]
	item := withRank(publicItem(view), rank, ranked)
	item.Prose = view.Entry.Prose
	if item.Parts, err = s.publicParts(r, view.ID, isPublic); err != nil {
		respond(w, 0, nil, err)
		return
	}
	if item.PlayHistory, err = s.playHistoryOfItem(r, view); err != nil {
		respond(w, 0, nil, err)
		return
	}
	if item.PartOf, err = s.publicWholeOf(r, view.ID, isPublic); err != nil {
		respond(w, 0, nil, err)
		return
	}
	if item.By, err = s.publicCreatorsOf(r, view.ID, isPublic); err != nil {
		respond(w, 0, nil, err)
		return
	}
	if item.Works, err = s.publicWorksOf(r, view.ID); err != nil {
		respond(w, 0, nil, err)
		return
	}
	if item.Pressings, err = s.Store.PressingsOf(r.Context(), view.ID); err != nil {
		respond(w, 0, nil, err)
		return
	}
	item.Sleeve = publicSleeveOf(view.Sleeve)
	if item.Editions, err = s.publicEditionsOf(r, view.ID, isPublic); err != nil {
		respond(w, 0, nil, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) publicEditionsOf(r *http.Request, itemID int64, isPublic publicRule) ([]PublicEdition, error) {
	editions, err := s.Store.EditionsOf(r.Context(), itemID)
	if err != nil || len(editions) == 0 {
		return nil, err
	}
	partIDs, err := s.Store.PartsOf(r.Context(), itemID)
	if err != nil {
		return nil, err
	}
	tracks, err := s.partViewsOf(r, partIDs, isPublic)
	if err != nil {
		return nil, err
	}
	public := make([]PublicEdition, 0, len(editions))
	for _, edition := range editions {
		tracklist := make([]PublicPart, 0, len(edition.Tracklist))
		for _, entry := range edition.Tracklist {
			tracklist = append(tracklist, tracks.listed(entry))
		}
		public = append(public, PublicEdition{Title: edition.Title, Year: edition.Year, Tracks: edition.Tracks, Link: edition.Link, Standing: edition.Standing, Tracklist: tracklist})
	}
	return public, nil
}

type partViews struct {
	byID     map[int64]store.ItemView
	playDays map[int64][]string
	isPublic publicRule
}

func (s *Server) partViewsOf(r *http.Request, itemIDs []int64, isPublic publicRule) (partViews, error) {
	parts := partViews{byID: map[int64]store.ItemView{}, isPublic: isPublic}
	views, err := s.Store.GetItems(r.Context(), itemIDs)
	if err != nil {
		return parts, err
	}
	for _, v := range views {
		parts.byID[v.ID] = v
	}
	parts.playDays, err = s.Store.PlayDays(r.Context(), itemIDs)
	return parts, err
}

func (p partViews) known(id int64) PublicPart {
	v := p.byID[id]
	part := PublicPart{Kind: v.Kind, Fields: withoutPrivateFields(v.Kind, v.Verdicts.Values), PlayHistory: playHistoryOf(p.playDays[id])}
	if v.Entry != nil && p.isPublic(v) {
		part.Scores = v.Entry.EveryScore()
		part.Slug = v.Slug
	}
	return part
}

func (p partViews) listed(entry store.TracklistEntry) PublicPart {
	if entry.ItemID == nil {
		return unknownPart(entry)
	}
	if _, isPart := p.byID[*entry.ItemID]; !isPart {
		return unknownPart(entry)
	}
	return p.known(*entry.ItemID)
}

func (s *Server) publicParts(r *http.Request, wholeID int64, isPublic publicRule) (*PublicParts, error) {
	partIDs, err := s.Store.PartsOf(r.Context(), wholeID)
	if err != nil {
		return nil, err
	}
	tracklist, err := s.Store.TracklistOf(r.Context(), wholeID)
	if err != nil || len(partIDs)+len(tracklist) == 0 {
		return nil, err
	}
	views, err := s.partViewsOf(r, partIDs, isPublic)
	if err != nil {
		return nil, err
	}
	parts := []PublicPart{}
	listed := map[int64]struct{}{}
	for _, entry := range tracklist {
		if entry.ItemID == nil {
			parts = append(parts, unknownPart(entry))
			continue
		}
		if _, isPart := views.byID[*entry.ItemID]; !isPart {
			parts = append(parts, unknownPart(entry))
			continue
		}
		if _, seen := listed[*entry.ItemID]; !seen {
			listed[*entry.ItemID] = struct{}{}
			parts = append(parts, views.known(*entry.ItemID))
		}
	}
	for _, id := range partIDs {
		if _, seen := listed[id]; !seen {
			parts = append(parts, views.known(id))
		}
	}
	partKind, found := kind.Get(parts[0].Kind)
	if !found {
		return nil, nil
	}
	settings, err := s.Store.KindSettings(r.Context(), partKind)
	if err != nil {
		return nil, err
	}
	return &PublicParts{Title: settings.Title, Items: parts}, nil
}

func unknownPart(entry store.TracklistEntry) PublicPart {
	fields := map[string]any{kind.FieldTitle: entry.Title}
	if entry.Duration != nil {
		fields[fieldDuration] = *entry.Duration
	}
	return PublicPart{Kind: kind.Track, Fields: fields}
}

func publicItem(v store.ItemView) PublicItem {
	return PublicItem{
		Kind:       v.Kind,
		Slug:       v.Slug,
		Fields:     withoutPrivateFields(v.Kind, v.Verdicts.Values),
		Status:     v.Entry.Status,
		Scores:     v.Entry.EveryScore(),
		Tags:       v.Entry.Tags,
		Blurb:      v.Entry.Blurb,
		TimeSpent:  v.Entry.TimeSpent,
		UpdatedAt:  dayOf(v.Entry.UpdatedAt),
		ProseWords: len(strings.Fields(v.Entry.Prose)),
		Takes:      publicTakes(v.Takes),
	}
}

func withoutPrivateFields(kindName string, values map[string]any) map[string]any {
	k, known := kind.Get(kindName)
	if !known {
		return values
	}
	public := maps.Clone(values)
	for _, name := range k.PrivateFieldNames() {
		delete(public, name)
	}
	return public
}

func publicTakes(takes []store.TakeView) []verdict.Take {
	public := make([]verdict.Take, 0, len(takes))
	for _, t := range takes {
		public = append(public, t.Public())
	}
	return public
}

func (s *Server) publicPlaces(r *http.Request, kindName string, among store.Among, ranks map[int64]PublicRank) (map[int64]int, error) {
	k, known := kind.Get(kindName)
	if !known || k.Leading != kind.MostMeasuredLeads {
		among = store.Everything
	}
	order, err := s.Store.PublicOrder(r.Context(), kindName, among)
	if err != nil {
		return nil, err
	}
	ordered := slices.Clone(order)
	if known && k.Leading == kind.ScoredLead {
		slices.SortStableFunc(ordered, func(a, b int64) int { return cmp.Compare(rankPlaceOf(ranks, a), rankPlaceOf(ranks, b)) })
	}
	places := make(map[int64]int, len(ordered))
	for i, id := range ordered {
		places[id] = i + 1
	}
	return places, nil
}

func rankPlaceOf(ranks map[int64]PublicRank, id int64) int {
	if rank, ranked := ranks[id]; ranked {
		return rank.Place
	}
	return math.MaxInt
}

const dayLength = len("2006-01-02")

func dayOf(at string) string {
	if len(at) < dayLength {
		return at
	}
	return at[:dayLength]
}

func (s *Server) publicWholeOf(r *http.Request, partID int64, isPublic publicRule) (*PublicWhole, error) {
	wholeIDs, err := s.Store.WholesOf(r.Context(), partID)
	if err != nil || len(wholeIDs) == 0 {
		return nil, err
	}
	wholes, err := s.Store.GetItems(r.Context(), wholeIDs)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(wholes, func(a, b store.ItemView) int { return cmp.Compare(releaseRank(a), releaseRank(b)) })
	for _, whole := range wholes {
		if isPublic(whole) {
			found := wholeOf(whole)
			return &found, nil
		}
	}
	return nil, nil
}

var releasesBestFirst = []string{"album", "single", "compilation"}

func releaseRank(v store.ItemView) int {
	albumType, _ := v.Verdicts.Values[fieldAlbumType].(string)
	if rank := slices.Index(releasesBestFirst, albumType); rank >= 0 {
		return rank
	}
	return len(releasesBestFirst)
}

func wholeOf(v store.ItemView) PublicWhole {
	title, _ := v.Verdicts.Values[kind.FieldTitle].(string)
	return PublicWhole{Kind: v.Kind, Slug: v.Slug, Title: title}
}

func (s *Server) publicCreatorsOf(r *http.Request, itemID int64, isPublic publicRule) ([]PublicWhole, error) {
	creatorIDs, err := s.Store.CreatorsOf(r.Context(), itemID)
	if err != nil || len(creatorIDs) == 0 {
		return nil, err
	}
	creators, err := s.Store.GetItems(r.Context(), creatorIDs)
	if err != nil {
		return nil, err
	}
	public := []PublicWhole{}
	for _, creator := range creators {
		if isPublic(creator) {
			public = append(public, wholeOf(creator))
		}
	}
	return public, nil
}

func (s *Server) publicWorksOf(r *http.Request, creatorID int64) ([]PublicWorks, error) {
	kinds, err := s.Store.KindsMadeBy(r.Context(), creatorID)
	if err != nil {
		return nil, err
	}
	works := []PublicWorks{}
	for _, kindName := range kinds {
		k, known := kind.Get(kindName)
		if !known {
			continue
		}
		made := store.MadeBy(creatorID).OnlyListed()
		shown, err := s.Store.CountPublic(r.Context(), kindName, made)
		if err != nil {
			return nil, err
		}
		if shown == 0 {
			continue
		}
		views, err := s.Store.PublicItems(r.Context(), kindName, made, worksListed, 0)
		if err != nil {
			return nil, err
		}
		items, err := s.listedPublicItems(r, kindName, made, views)
		if err != nil {
			return nil, err
		}
		histories, err := s.playHistoriesOf(r, views)
		if err != nil {
			return nil, err
		}
		for i := range items {
			items[i].PlayHistory = histories[i]
		}
		settings, err := s.Store.KindSettings(r.Context(), k)
		if err != nil {
			return nil, err
		}
		works = append(works, PublicWorks{Kind: kindName, Title: settings.Title, Shown: shown, Items: items})
	}
	return works, nil
}
