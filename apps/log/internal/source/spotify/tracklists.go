package spotify

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"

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
)

type albumTracklist struct {
	Name   string `json:"name"`
	Tracks struct {
		Items []reading.TracklistEntry `json:"items"`
		Total int                      `json:"total"`
	} `json:"tracks"`
}

type tracklistToFill struct {
	album    record.Identity
	trackIDs []string
}

func RecordingKey(t reading.SpotifyTrack) string {
	if t.ExternalIDs.ISRC != "" {
		return t.ExternalIDs.ISRC
	}
	return recordingWithoutISRC + t.ID
}

func fillTracklists(ctx context.Context, st *store.Store, c *Client, p *syncs.Progress) error {
	if err := fetchAlbumsWithoutTracklists(ctx, st, c, p); err != nil {
		return err
	}
	toFill, err := tracklistsOutOfStep(ctx, st, p)
	if err != nil || len(toFill) == 0 {
		return err
	}
	wanted := []string{}
	for _, list := range toFill {
		wanted = append(wanted, list.trackIDs...)
	}
	fetched, err := c.Tracks(ctx, slices.Compact(slices.Sorted(slices.Values(wanted))))
	if err != nil {
		p.Problem("%s: %v", record.SourceSpotifyTrack, err)
	}
	for _, raw := range fetched {
		if spotifyID, _, err := knowTrack(ctx, st, p, raw); err != nil {
			p.Problem("track %s: %v", spotifyID, err)
		}
	}
	for _, list := range toFill {
		unknown, err := unknownTracks(ctx, st, list.trackIDs)
		if err != nil {
			return err
		}
		if len(unknown) > 0 {
			p.Problem("album %s: %d of its %d tracks came back", list.album.ExternalID, len(list.trackIDs)-len(unknown), len(list.trackIDs))
			continue
		}
		p.Add(CountTracklists, 1)
		p.ChangedData()
	}
	return ctx.Err()
}

func knowPlayedTracks(ctx context.Context, st *store.Store, c *Client, p *syncs.Progress) error {
	unknown, err := st.ObservedButUnknown(ctx, ObservationSource, record.SignalPlay, record.SourceSpotifyTrackID)
	if err != nil || len(unknown) == 0 {
		return err
	}
	fetched, err := c.Tracks(ctx, unknown)
	if err != nil {
		p.Problem("%s: %v", record.SourceSpotifyTrack, err)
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
	for _, trackID := range unknown {
		if _, known := returned[trackID]; !known {
			p.Problem("played track %s did not come back", trackID)
		}
	}
	if len(returned) > 0 {
		p.ChangedData()
	}
	return ctx.Err()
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

func fetchAlbumsWithoutTracklists(ctx context.Context, st *store.Store, c *Client, p *syncs.Progress) error {
	albums, err := st.LoggedIdentitiesNotDismissed(ctx, kind.Album, record.SourceSpotifyAlbum)
	if err != nil {
		return err
	}
	wanted := map[string]struct{}{}
	for _, albumIdentity := range albums {
		claim, err := st.ClaimOf(ctx, albumIdentity, record.SourceSpotifyAlbum)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		var album albumTracklist
		if json.Unmarshal(claim.Data, &album) == nil && album.Tracks.Total == 0 && len(album.Tracks.Items) == 0 {
			wanted[claim.ExternalID] = struct{}{}
		}
	}
	if len(wanted) == 0 {
		return nil
	}
	fetched, err := c.Albums(ctx, slices.Sorted(maps.Keys(wanted)))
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
		if _, asked := wanted[album.ID]; !asked {
			continue
		}
		if err := st.PutClaim(ctx, record.Identity{Source: record.SourceSpotifyAlbum, ExternalID: album.ID}, raw); err != nil {
			p.Problem("%s %s: %v", record.SourceSpotifyAlbum, album.ID, err)
		}
	}
	return ctx.Err()
}

func tracklistsOutOfStep(ctx context.Context, st *store.Store, p *syncs.Progress) ([]tracklistToFill, error) {
	albums, err := st.LoggedIdentitiesNotDismissed(ctx, kind.Album, record.SourceSpotifyAlbum)
	if err != nil {
		return nil, err
	}
	toFill := []tracklistToFill{}
	for _, albumIdentity := range albums {
		claim, err := st.ClaimOf(ctx, albumIdentity, record.SourceSpotifyAlbum)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var album albumTracklist
		if err := json.Unmarshal(claim.Data, &album); err != nil {
			p.Problem("album %s: %v", albumIdentity.ExternalID, err)
			continue
		}
		trackIDs := reading.InTracklistOrder(album.Tracks.Items)
		if album.Tracks.Total > len(trackIDs) {
			p.Problem("%s lists %d of its %d tracks", album.Name, len(trackIDs), album.Tracks.Total)
			continue
		}
		unknown, err := unknownTracks(ctx, st, trackIDs)
		if err != nil {
			return nil, err
		}
		if len(unknown) > 0 {
			toFill = append(toFill, tracklistToFill{album: albumIdentity, trackIDs: trackIDs})
		}
	}
	return toFill, nil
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
