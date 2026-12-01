package spotify_test

import (
	"context"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/spotify"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/syncs"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

func (h *harness) importHistory(t *testing.T, history *spotify.History, rows ...spotify.HistoryRow) syncs.Report {
	t.Helper()
	if _, err := history.Add(rows); err != nil {
		t.Fatal(err)
	}
	sync, err := syncs.New(context.Background(), spotify.HistorySyncName, record.SourceSpotify, history.Work, h.store, nil)
	if err != nil {
		t.Fatal(err)
	}
	return sync.Run(context.Background())
}

func historyOf(h *harness) *spotify.History {
	return spotify.NewHistory(h.store, h.syncer.Client)
}

func historyRow(at, trackID string, ms int64) spotify.HistoryRow {
	return spotify.HistoryRow{PlayedAt: at, MSPlayed: ms, TrackName: "Song " + trackID, TrackURI: "spotify:track:" + trackID}
}

const historyAlbum = `{"id":"H","name":"History","artists":[{"id":"X","name":"Xena"}]}`

func TestHistoryPlaysOfThirtySecondsLandOnTheirTracks(t *testing.T) {
	fake := newFake()
	fake.trackAlbums = map[string]string{"S": historyAlbum}
	h := newHarness(t, fake, spotify.Connected)
	report := h.importHistory(t, historyOf(h),
		historyRow("2019-03-01T10:00:00Z", "S", 30000),
		historyRow("2019-03-01T10:05:00Z", "S", 29999),
		spotify.HistoryRow{PlayedAt: "2019-03-01T10:10:00Z", MSPlayed: 600000},
	)
	if report.State != syncs.Succeeded || len(report.Problems) != 0 || report.Counts[spotify.CountPlays] != 1 {
		t.Fatalf("report = %+v", report)
	}
	plays := h.recorded(t, record.Identity{Source: record.SourceSpotifyTrackID, ExternalID: "S"}, record.SignalPlay)
	if len(plays) != 1 || plays[0].Key != "history-play:2019-03-01T10:00:00Z:S" || plays[0].ObservedAt != "2019-03-01T10:00:00Z" ||
		!sameJSON(t, plays[0].Data, `{"trackId":"S","trackName":"Song S","playedAt":"2019-03-01T10:00:00Z","albumId":"H","msPlayed":30000}`) {
		t.Fatalf("plays = %+v", plays)
	}
	if status, setBy := h.status(t, h.item(t, record.SourceSpotifyTrackID, "S")); status != kind.Listened || setBy != spotify.RuleTrack {
		t.Fatalf("track status = %s by %s, want listened by %s", status, setBy, spotify.RuleTrack)
	}
}

func TestHistoryStopsWhereTheHourlySyncBegan(t *testing.T) {
	fake := newFake()
	fake.trackAlbums = map[string]string{"S": historyAlbum}
	h := newHarness(t, fake, spotify.Connected)
	h.runPlays(t)
	report := h.importHistory(t, historyOf(h),
		historyRow("2026-11-14T19:59:59Z", "S", 60000),
		historyRow("2026-11-14T20:00:00Z", "T", 60000),
	)
	if report.Counts[spotify.CountPlays] != 1 || report.Counts[spotify.CountLeftToHourlySync] != 1 {
		t.Fatalf("report = %+v", report)
	}
	if plays := h.recorded(t, record.Identity{Source: record.SourceSpotifyTrackID, ExternalID: "T"}, record.SignalPlay); len(plays) != 1 {
		t.Fatalf("plays of T = %+v, want only the hourly one", plays)
	}
}

func TestHistoryImportedTwiceRecordsEachPlayOnce(t *testing.T) {
	fake := newFake()
	fake.trackAlbums = map[string]string{"S": historyAlbum}
	h := newHarness(t, fake, spotify.Connected)
	history := historyOf(h)
	h.importHistory(t, history, historyRow("2019-03-01T10:00:00Z", "S", 60000))
	fetches := fake.trackFetches.Load()
	if report := h.importHistory(t, history); fake.trackFetches.Load() != fetches || report.Counts[spotify.CountPlays] != 0 {
		t.Fatalf("report = %+v, want an empty run once the history is in", report)
	}
	h.importHistory(t, history, historyRow("2019-03-01T10:00:00Z", "S", 60000))
	if plays := h.recorded(t, record.Identity{Source: record.SourceSpotifyTrackID, ExternalID: "S"}, record.SignalPlay); len(plays) != 1 {
		t.Fatalf("plays = %+v, want one", plays)
	}
}
