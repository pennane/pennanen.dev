package spotify

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/syncs"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

const (
	CountTracks          = "tracks"
	CountTracklists      = "tracklists"
	recordingWithoutISRC = "spotify:"
	AlbumTypeAlbum       = "album"
	AlbumTypeSingle      = "single"
	AlbumTypeCompilation = "compilation"
	tracklistsPerSync    = 1000
)

type albumTracklist struct {
	Name   string `json:"name"`
	Tracks struct {
		Items []reading.TracklistEntry `json:"items"`
		Total int                      `json:"total"`
	} `json:"tracks"`
}

func RecordingKey(t reading.SpotifyTrack) string {
	if t.ExternalIDs.ISRC != "" {
		return t.ExternalIDs.ISRC
	}
	return recordingWithoutISRC + t.ID
}

func fillTracklists(ctx context.Context, st *store.Store, c *Client, p *syncs.Progress) error {
	releases, err := releasesToFill(ctx, st)
	if err != nil {
		return err
	}
	wanted, err := withoutTracklists(ctx, st, releases)
	if err != nil || len(wanted) == 0 {
		return err
	}
	fetched, err := c.Albums(ctx, wanted[:min(len(wanted), tracklistsPerSync)])
	if err != nil {
		p.Problem("%s: %v", record.SourceSpotifyAlbum, err)
	}
	for _, raw := range fetched {
		var album struct {
			ID string `json:"id"`
			albumTracklist
		}
		if json.Unmarshal(raw, &album) != nil || len(album.Tracks.Items) == 0 {
			continue
		}
		if !slices.Contains(wanted, album.ID) {
			continue
		}
		if err := st.PutClaim(ctx, record.Identity{Source: record.SourceSpotifyAlbum, ExternalID: album.ID}, raw); err != nil {
			p.Problem("%s %s: %v", record.SourceSpotifyAlbum, album.ID, err)
			continue
		}
		p.Add(CountTracklists, 1)
		p.ChangedData()
	}
	return ctx.Err()
}

func releasesToFill(ctx context.Context, st *store.Store) ([]record.Identity, error) {
	logged, err := st.LoggedIdentitiesNotDismissed(ctx, kind.Album, record.SourceSpotifyAlbum)
	if err != nil {
		return nil, err
	}
	played, err := st.PlayedReleases(ctx, AlbumTypeCompilation)
	if err != nil {
		return nil, err
	}
	return slices.CompactFunc(slices.SortedFunc(slices.Values(append(logged, played...)), byExternalID), sameIdentity), nil
}

func byExternalID(a, b record.Identity) int { return strings.Compare(a.ExternalID, b.ExternalID) }

func sameIdentity(a, b record.Identity) bool { return a == b }

func withoutTracklists(ctx context.Context, st *store.Store, releases []record.Identity) ([]string, error) {
	wanted := []string{}
	for _, release := range releases {
		claim, err := st.ClaimOf(ctx, release, record.SourceSpotifyAlbum)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var album albumTracklist
		if json.Unmarshal(claim.Data, &album) == nil && album.Tracks.Total == 0 && len(album.Tracks.Items) == 0 {
			wanted = append(wanted, claim.ExternalID)
		}
	}
	return wanted, nil
}

func knowPlayedTracks(ctx context.Context, st *store.Store, c *Client, p *syncs.Progress, unknown []string) {
	if len(unknown) == 0 {
		return
	}
	fetched, fetchErr := c.Tracks(ctx, unknown)
	if fetchErr != nil {
		p.Problem("%s: %v", record.SourceSpotifyTrack, fetchErr)
	}
	returned := map[string]struct{}{}
	for _, raw := range fetched {
		spotifyID, _, err := knowTrack(ctx, st, p, raw)
		if err != nil {
			p.Problem("track %s: %v", spotifyID, err)
			continue
		}
		returned[spotifyID] = struct{}{}
	}
	if gone := len(unknown) - len(returned); gone > 0 && fetchErr == nil {
		p.Problem("played tracks Spotify did not return: %d", gone)
	}
	if len(returned) > 0 {
		p.ChangedData()
	}
}

func unknownTracks(ctx context.Context, st *store.Store, trackIDs []string) ([]string, error) {
	unknown := []string{}
	for _, trackID := range trackIDs {
		_, err := st.FindByIdentity(ctx, record.SourceSpotifyTrackID, trackID)
		switch {
		case errors.Is(err, store.ErrNotFound):
			unknown = append(unknown, trackID)
		case err != nil:
			return nil, err
		}
	}
	return unknown, nil
}

func knowTrack(ctx context.Context, st *store.Store, p *syncs.Progress, raw json.RawMessage) (string, record.Identity, error) {
	var t reading.SpotifyTrack
	if err := json.Unmarshal(raw, &t); err != nil {
		return "", record.Identity{}, err
	}
	if t.ID == "" {
		return "", record.Identity{}, errors.New("a spotify track without an id")
	}
	id := record.Identity{Source: record.SourceSpotifyTrack, ExternalID: RecordingKey(t)}
	_, err := st.ClaimOf(ctx, id, record.SourceSpotifyTrack)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return t.ID, id, err
	}
	if err := st.PutClaim(ctx, id, raw); err != nil {
		return t.ID, id, err
	}
	if err != nil {
		p.Add(CountTracks, 1)
	}
	return t.ID, id, nil
}

func knowCreditedArtists(ctx context.Context, st *store.Store, c *Client, p *syncs.Progress) error {
	unknown, err := st.LinkedButUnknown(ctx, record.SourceSpotifyTrack, record.SourceSpotifyArtist)
	if err != nil {
		return err
	}
	unknown = slices.DeleteFunc(unknown, func(id string) bool { return id == kind.VariousArtists })
	if len(unknown) == 0 {
		return nil
	}
	fetched, err := c.Artists(ctx, unknown)
	if err != nil {
		p.Problem("%s: %v", record.SourceSpotifyArtist, err)
	}
	for _, raw := range fetched {
		var artist reference
		if json.Unmarshal(raw, &artist) != nil || artist.ID == "" {
			continue
		}
		if err := st.PutClaim(ctx, record.Identity{Source: record.SourceSpotifyArtist, ExternalID: artist.ID}, raw); err != nil {
			p.Problem("%s %s: %v", record.SourceSpotifyArtist, artist.ID, err)
			continue
		}
		p.Add(CountArtists, 1)
		p.ChangedData()
	}
	return ctx.Err()
}
