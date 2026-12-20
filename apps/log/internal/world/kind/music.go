package kind

import (
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
)

const (
	Artist = "artist"
	Album  = "album"
	Track  = "track"

	FieldListening       = "listening"
	FieldPlays           = "plays"
	FieldAllTimeRank     = "all_time_rank"
	FieldUnheardTracks   = "unheard_tracks"
	FieldBackToBackPlays = "back_to_back_plays"
	FieldHeardShare      = "heard_share"
	FieldListens         = "listens"
	FieldRecentListens   = "recent_listens"
	FieldAlbumType       = "album_type"
	FieldCopies          = "copies"

	AlbumTypeAlbum = "album"

	Listening = "listening"
	Listened  = "listened"

	Thousandths       int64 = 1000
	HeardThroughShare int64 = 800

	VariousArtists = "0LyfQWJT6nXafLPZqxe9Of"

	DiscogsVariousArtists = "194"

	RecentListeningDays = 90
)

var listeningField = onlyForAP(measuredBySpotify(FieldListening))

type ListeningSettings struct {
	HalfLifeDays int        `json:"halfLifeDays"`
	BandFloors   BandFloors `json:"bandFloors"`
}

const day = 24 * time.Hour

func (l ListeningSettings) HalfLife() time.Duration { return time.Duration(l.HalfLifeDays) * day }

func DefaultHalfLives() map[string]time.Duration {
	halfLives := map[string]time.Duration{}
	for _, k := range All() {
		if k.DefaultListening != nil {
			halfLives[k.Name] = k.DefaultListening.HalfLife()
		}
	}
	return halfLives
}

func measuredBySpotify(name string) Field {
	return Field{
		Name:                    name,
		Type:                    Int,
		SourcesBestFirstAfterAP: []string{},
		MeasuredBy:              record.SourceSpotify,
		About:                   AboutAP,
	}
}

var copiesField = Field{
	Name:                    FieldCopies,
	Type:                    Int,
	SourcesBestFirstAfterAP: []string{},
	MeasuredBy:              record.SourceDiscogs,
	About:                   AboutAP,
	Reach:                   Everyone,
	Buckets:                 []int64{1},
}

var discogsAlbumTake = Take{
	Source: record.SourceDiscogsTake,
	Fields: []Field{{Name: "date_added", Type: PartialDate}},
}

func onlyForAP(f Field) Field {
	f.Reach = OnlyAP
	return f
}

func init() {
	register(Kind{
		Name:             Artist,
		DefaultTitle:     "artists",
		Statuses:         []string{Untriaged, Listening, Listened},
		StatusesToScore:  []string{Listening, Listened},
		StatusesShown:    []string{Listening, Listened},
		DefaultAxes:      []string{Prestige, Quality},
		RankedAxis:       Prestige,
		IdentitySource:   record.SourceSpotifyArtist,
		Leading:          MostMeasuredLeads,
		UnrankedOrder:    FieldListening,
		Listing:          ListedOffNoise,
		DefaultListening: &ListeningSettings{HalfLifeDays: 91, BandFloors: BandFloors{20, 300, 3, 30, 5}},
		Fields: []Field{
			{Name: FieldTitle, Type: Text, SourcesBestFirstAfterAP: []string{record.SourceSpotifyArtist, record.SourceDiscogsArtist}},
			{Name: FieldGenres, Type: StringList, SourcesBestFirstAfterAP: []string{record.SourceSpotifyArtist}},
			{Name: "image", Type: Picture, Shape: Square, SourcesBestFirstAfterAP: []string{record.SourceSpotifyArtist}},
			{Name: "popularity", Type: Int, SourcesBestFirstAfterAP: []string{record.SourceSpotifyArtist}},
			{Name: "followers", Type: Int, SourcesBestFirstAfterAP: []string{record.SourceSpotifyArtist}},
			listeningField,
			measuredBySpotify(FieldPlays),
			{Name: "spotify_id", Type: Text, SourcesBestFirstAfterAP: []string{record.SourceSpotifyArtist}},
			{Name: "link", Type: URL, SourcesBestFirstAfterAP: []string{record.SourceSpotifyArtist, record.SourceDiscogsArtist}},
			copiesField,
		},
	})
	register(Kind{
		Name:             Album,
		DefaultTitle:     "albums",
		Statuses:         []string{Untriaged, Want, Listened},
		StatusesToScore:  []string{Listened},
		StatusesShown:    []string{Listened},
		DefaultAxes:      []string{Prestige, Quality},
		RankedAxis:       Prestige,
		IdentitySource:   record.SourceSpotifyAlbum,
		Leading:          MostMeasuredLeads,
		UnrankedOrder:    FieldListening,
		Listing:          ListedWhenHeardThrough,
		DefaultListening: &ListeningSettings{HalfLifeDays: 365, BandFloors: BandFloors{2, 10, 0.5, 2, 0.5}},
		Fields: []Field{
			{Name: FieldTitle, Type: Text, SourcesBestFirstAfterAP: []string{record.SourceSpotifyAlbum, record.SourceDiscogsRelease}},
			{Name: "artists", Type: StringList, SourcesBestFirstAfterAP: []string{record.SourceSpotifyAlbum, record.SourceDiscogsRelease}},
			{Name: "released", Type: PartialDate, SourcesBestFirstAfterAP: []string{record.SourceSpotifyAlbum, record.SourceDiscogsRelease}},
			{Name: FieldAlbumType, Type: Text, SourcesBestFirstAfterAP: []string{record.SourceSpotifyAlbum, record.SourceDiscogsRelease}},
			{Name: "tracks", Type: Int, SourcesBestFirstAfterAP: []string{record.SourceSpotifyAlbum}, Buckets: []int64{1, 2, 4, 7, 11, 15}},
			{Name: "label", Type: Text, SourcesBestFirstAfterAP: []string{record.SourceSpotifyAlbum, record.SourceDiscogsRelease}},
			{Name: FieldGenres, Type: StringList, SourcesBestFirstAfterAP: []string{record.SourceSpotifyAlbum}, InheritedThrough: LinkBy},
			{Name: "popularity", Type: Int, SourcesBestFirstAfterAP: []string{record.SourceSpotifyAlbum}},
			listeningField,
			measuredBySpotify(FieldPlays),
			measuredBySpotify(FieldBackToBackPlays),
			onlyForAP(measuredBySpotify(FieldUnheardTracks)),
			onlyForAP(measuredBySpotify(FieldHeardShare)),
			{Name: "cover", Type: Picture, Shape: Square, SourcesBestFirstAfterAP: []string{record.SourceSpotifyAlbum, record.SourceDiscogsRelease}},
			{Name: "spotify_id", Type: Text, SourcesBestFirstAfterAP: []string{record.SourceSpotifyAlbum}},
			{Name: "link", Type: URL, SourcesBestFirstAfterAP: []string{record.SourceSpotifyAlbum, record.SourceDiscogsRelease}},
			copiesField,
		},
		Takes: []Take{discogsAlbumTake},
	})
	register(Kind{
		Name:            Track,
		DefaultTitle:    "tracks",
		Statuses:        []string{Untriaged, Listened},
		StatusesToScore: []string{Listened},
		StatusesShown:   []string{Listened},
		DefaultAxes:     []string{Prestige, Quality},
		RankedAxis:      Prestige,
		IdentitySource:  record.SourceSpotifyTrack,
		Leading:         MostMeasuredLeads,
		UnrankedOrder:   FieldPlays,
		Listing:         ListedFromPlays,
		Fields: []Field{
			{Name: FieldTitle, Type: Text, SourcesBestFirstAfterAP: []string{record.SourceSpotifyTrack}},
			{Name: "artists", Type: StringList, SourcesBestFirstAfterAP: []string{record.SourceSpotifyTrack}},
			{Name: "album", Type: Text, SourcesBestFirstAfterAP: []string{record.SourceSpotifyTrack}},
			{Name: "duration", Type: Int, SourcesBestFirstAfterAP: []string{record.SourceSpotifyTrack}},
			{Name: "popularity", Type: Int, SourcesBestFirstAfterAP: []string{record.SourceSpotifyTrack}},
			{Name: "isrc", Type: Text, SourcesBestFirstAfterAP: []string{record.SourceSpotifyTrack}},
			measuredBySpotify(FieldPlays),
			measuredBySpotify(FieldAllTimeRank),
			{Name: "cover", Type: Picture, Shape: Square, SourcesBestFirstAfterAP: []string{record.SourceSpotifyTrack}},
			{Name: "spotify_id", Type: Text, SourcesBestFirstAfterAP: []string{record.SourceSpotifyTrack}},
			{Name: "link", Type: URL, SourcesBestFirstAfterAP: []string{record.SourceSpotifyTrack}},
		},
	})
}
