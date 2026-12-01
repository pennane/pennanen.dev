package spotify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/syncs"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
)

const (
	HistorySyncName       = "spotify-history"
	CountLeftToHourlySync = "plays-left-to-the-hourly-sync"
	shortestCountedPlay   = 30 * time.Second
	trackURIPrefix        = "spotify:track:"
	historyPlayKeyPrefix  = "history-play"
	hourlyPlayKeyPrefix   = record.SignalPlay + ":"
)

type HistoryRow struct {
	PlayedAt  string `json:"ts"`
	MSPlayed  int64  `json:"ms_played"`
	TrackName string `json:"master_metadata_track_name"`
	TrackURI  string `json:"spotify_track_uri"`
}

type historyPlay struct {
	trackID   string
	trackName string
	playedAt  time.Time
	msPlayed  int64
}

type historyPlayData struct {
	TrackID   string `json:"trackId"`
	TrackName string `json:"trackName"`
	PlayedAt  string `json:"playedAt"`
	AlbumID   string `json:"albumId,omitempty"`
	MSPlayed  int64  `json:"msPlayed"`
}

type History struct {
	Store  *store.Store
	Client *Client

	mu      sync.Mutex
	pending []historyPlay
}

func NewHistory(s *store.Store, c *Client) *History {
	return &History{Store: s, Client: c}
}

func (h *History) Add(rows []HistoryRow) (int, error) {
	plays := []historyPlay{}
	for _, row := range rows {
		play, counted, err := countedPlay(row)
		if err != nil {
			return 0, err
		}
		if counted {
			plays = append(plays, play)
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.pending = append(h.pending, plays...)
	return len(h.pending), nil
}

func countedPlay(row HistoryRow) (historyPlay, bool, error) {
	trackID, isTrack := strings.CutPrefix(row.TrackURI, trackURIPrefix)
	if !isTrack || trackID == "" || time.Duration(row.MSPlayed)*time.Millisecond < shortestCountedPlay {
		return historyPlay{}, false, nil
	}
	playedAt, err := time.Parse(time.RFC3339, row.PlayedAt)
	if err != nil {
		return historyPlay{}, false, fmt.Errorf("a play at %q: %w", row.PlayedAt, err)
	}
	return historyPlay{trackID: trackID, trackName: row.TrackName, playedAt: playedAt.UTC(), msPlayed: row.MSPlayed}, true, nil
}

func (h *History) Work(ctx context.Context, p *syncs.Progress) error {
	h.mu.Lock()
	plays := slices.Clone(h.pending)
	h.mu.Unlock()
	if len(plays) == 0 {
		return nil
	}
	beforeHourly, err := h.beforeTheHourlySync(ctx, plays)
	if err != nil {
		return err
	}
	p.Add(CountLeftToHourlySync, len(plays)-len(beforeHourly))
	albums := h.knowTracks(ctx, p, beforeHourly)
	if err := h.observe(ctx, p, beforeHourly, albums); err != nil {
		return err
	}
	h.mu.Lock()
	h.pending = h.pending[len(plays):]
	h.mu.Unlock()
	return ctx.Err()
}

func (h *History) beforeTheHourlySync(ctx context.Context, plays []historyPlay) ([]historyPlay, error) {
	oldest, err := h.Store.OldestObservedAt(ctx, ObservationSource, record.SignalPlay, hourlyPlayKeyPrefix)
	if errors.Is(err, store.ErrNotFound) {
		return plays, nil
	}
	if err != nil {
		return nil, err
	}
	hourlyBegan, err := time.Parse(time.RFC3339, oldest)
	if err != nil {
		return nil, fmt.Errorf("the oldest hourly play %q: %w", oldest, err)
	}
	return slices.DeleteFunc(plays, func(play historyPlay) bool { return !play.playedAt.Before(hourlyBegan) }), nil
}

func (h *History) knowTracks(ctx context.Context, p *syncs.Progress, plays []historyPlay) map[string]string {
	played := map[string]struct{}{}
	for _, play := range plays {
		played[play.trackID] = struct{}{}
	}
	fetched, fetchErr := h.Client.Tracks(ctx, slices.Sorted(maps.Keys(played)))
	if fetchErr != nil {
		p.Problem("%s: %v", record.SourceSpotifyTrack, fetchErr)
	}
	recorder := NewRecorder(h.Store)
	albums := map[string]string{}
	for _, raw := range fetched {
		spotifyID, _, err := knowTrack(ctx, h.Store, p, raw)
		if err != nil {
			p.Problem("track %s: %v", spotifyID, err)
			continue
		}
		var t track
		if err := json.Unmarshal(raw, &t); err != nil || len(t.Album) == 0 {
			continue
		}
		album, err := recorder.KnowAlbum(ctx, p, t.Album, Simplified)
		if err != nil {
			p.Problem("album of track %s: %v", spotifyID, err)
			continue
		}
		albums[spotifyID] = album.ExternalID
	}
	if gone := len(played) - len(albums); gone > 0 && fetchErr == nil {
		p.Problem("played tracks Spotify did not return with an album: %d", gone)
	}
	return albums
}

func (h *History) observe(ctx context.Context, p *syncs.Progress, plays []historyPlay, albums map[string]string) error {
	recorder := NewRecorder(h.Store)
	for _, play := range plays {
		if err := ctx.Err(); err != nil {
			return err
		}
		playedAt := play.playedAt.Format(time.RFC3339)
		about := record.Identity{Source: record.SourceSpotifyTrackID, ExternalID: play.trackID}
		key := fmt.Sprintf("%s:%s:%s", historyPlayKeyPrefix, playedAt, play.trackID)
		data := historyPlayData{TrackID: play.trackID, TrackName: play.trackName, PlayedAt: playedAt, AlbumID: albums[play.trackID], MSPlayed: play.msPlayed}
		outcome, err := recorder.Observe(ctx, p, about, record.SignalPlay, key, playedAt, CountPlays, data)
		if err != nil {
			p.Problem("play %s: %v", play.trackName, err)
			continue
		}
		if outcome == store.Observed {
			p.ChangedData()
		}
	}
	return nil
}
