package kind

import (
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

	Listening = "listening"
	Listened  = "listened"

	VariousArtists = "0LyfQWJT6nXafLPZqxe9Of"
)

var listeningField = measuredBySpotify(FieldListening)

func measuredBySpotify(name string) Field {
	return Field{
		Name:                    name,
		Type:                    Int,
		SourcesBestFirstAfterAP: []string{},
		MeasuredBy:              record.SourceSpotify,
		About:                   AboutAP,
	}
}

func onlyForAP(f Field) Field {
	f.Reach = OnlyAP
	return f
}

func init() {
	register(Kind{
		Name:            Artist,
		DefaultTitle:    "artists",
		Statuses:        []string{Untriaged, Listening, Listened},
		StatusesToScore: []string{Listening, Listened},
		StatusesShown:   []string{Listening, Listened},
		DefaultAxes:     []string{Prestige, Quality},
		RankedAxis:      Prestige,
		IdentitySource:  record.SourceSpotifyArtist,
		Leading:         MostMeasuredLeads,
		UnrankedOrder:   FieldListening,
		Fields: []Field{
			{Name: FieldTitle, Type: Text, SourcesBestFirstAfterAP: []string{record.SourceSpotifyArtist}},
			{Name: "genres", Type: StringList, SourcesBestFirstAfterAP: []string{record.SourceSpotifyArtist}},
			{Name: "image", Type: Picture, Shape: Square, SourcesBestFirstAfterAP: []string{record.SourceSpotifyArtist}},
			{Name: "popularity", Type: Int, SourcesBestFirstAfterAP: []string{record.SourceSpotifyArtist}},
			{Name: "followers", Type: Int, SourcesBestFirstAfterAP: []string{record.SourceSpotifyArtist}},
			listeningField,
			measuredBySpotify(FieldPlays),
			{Name: "spotify_id", Type: Text, SourcesBestFirstAfterAP: []string{record.SourceSpotifyArtist}},
			{Name: "link", Type: URL, SourcesBestFirstAfterAP: []string{record.SourceSpotifyArtist}},
		},
	})
	register(Kind{
		Name:            Album,
		DefaultTitle:    "albums",
		Statuses:        []string{Untriaged, Want, Listened},
		StatusesToScore: []string{Listened},
		StatusesShown:   []string{Listened},
		DefaultAxes:     []string{Prestige, Quality},
		RankedAxis:      Prestige,
		IdentitySource:  record.SourceSpotifyAlbum,
		Leading:         MostMeasuredLeads,
		UnrankedOrder:   FieldListening,
		UnlistedWhile:   FieldUnheardTracks,
		Fields: []Field{
			{Name: FieldTitle, Type: Text, SourcesBestFirstAfterAP: []string{record.SourceSpotifyAlbum}},
			{Name: "artists", Type: StringList, SourcesBestFirstAfterAP: []string{record.SourceSpotifyAlbum}},
			{Name: "released", Type: PartialDate, SourcesBestFirstAfterAP: []string{record.SourceSpotifyAlbum}},
			{Name: "album_type", Type: Text, SourcesBestFirstAfterAP: []string{record.SourceSpotifyAlbum}},
			{Name: "tracks", Type: Int, SourcesBestFirstAfterAP: []string{record.SourceSpotifyAlbum}},
			{Name: "label", Type: Text, SourcesBestFirstAfterAP: []string{record.SourceSpotifyAlbum}},
			{Name: "genres", Type: StringList, SourcesBestFirstAfterAP: []string{record.SourceSpotifyAlbum}, InheritedThrough: LinkBy},
			{Name: "popularity", Type: Int, SourcesBestFirstAfterAP: []string{record.SourceSpotifyAlbum}},
			listeningField,
			measuredBySpotify(FieldPlays),
			measuredBySpotify(FieldBackToBackPlays),
			onlyForAP(measuredBySpotify(FieldUnheardTracks)),
			{Name: "cover", Type: Picture, Shape: Square, SourcesBestFirstAfterAP: []string{record.SourceSpotifyAlbum}},
			{Name: "spotify_id", Type: Text, SourcesBestFirstAfterAP: []string{record.SourceSpotifyAlbum}},
			{Name: "link", Type: URL, SourcesBestFirstAfterAP: []string{record.SourceSpotifyAlbum}},
		},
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
