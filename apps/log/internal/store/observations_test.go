package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
)

func TestItemsLastObservedAs(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	a, err := knowItem(ctx, s, record.Identity{Source: record.SourceSpotifyAlbum, ExternalID: "a"}, map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	b, err := knowItem(ctx, s, record.Identity{Source: record.SourceSpotifyAlbum, ExternalID: "b"}, map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	observe := func(itemID int64, signal, key, at string) {
		t.Helper()
		if _, err := observeOnItem(ctx, s, store.Observation{ItemID: itemID, Source: "spotify", Signal: signal, Key: key, ObservedAt: at, Data: json.RawMessage(`{}`)}); err != nil {
			t.Fatal(err)
		}
	}
	observe(a, "saved", "saved:a", "2026-11-01T10:00:00Z")
	observe(a, "unsaved", "unsaved:a", "2026-11-02T10:00:00Z")
	observe(b, "saved", "saved:b", "2026-11-01T10:00:00Z")

	got, err := s.IdentitiesLastObservedAs(ctx, "spotify", []string{"saved", "unsaved"}, "saved")
	if err != nil {
		t.Fatal(err)
	}
	if want := []record.Identity{{Source: record.SourceSpotifyAlbum, ExternalID: "b"}}; !slices.Equal(got, want) {
		t.Fatalf("identities = %v, want %v", got, want)
	}
}

func TestNewestObservationIsTheLatestAboutAnIdentity(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	list := record.Identity{Source: "spotify", ExternalID: "top-track-list:short_term"}
	if _, err := s.NewestObservation(ctx, list); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("err = %v, want not found", err)
	}
	for _, day := range []string{"2026-11-02", "2026-11-01"} {
		if _, err := s.Observe(ctx, record.Observation{About: list, Source: "spotify", Signal: "top-track-list", Key: "top-track-list:short_term:" + day, ObservedAt: day + "T03:00:00Z", Data: json.RawMessage(`{"day":"` + day + `"}`)}); err != nil {
			t.Fatal(err)
		}
	}
	newest, err := s.NewestObservation(ctx, list)
	if err != nil || newest.Key != "top-track-list:short_term:2026-11-02" || newest.About != list || string(newest.Data) != `{"day":"2026-11-02"}` {
		t.Fatalf("newest = %+v, %v", newest, err)
	}
}

func TestPlayDaysAreDaysWithoutTimes(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	track, err := knowItem(ctx, s, record.Identity{Source: record.SourceSpotifyAlbum, ExternalID: "t"}, map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range []string{"2026-11-20T08:00:00.000Z", "2026-11-14T15:54:00.000Z"} {
		if _, err := observeOnItem(ctx, s, store.Observation{ItemID: track, Source: "spotify", Signal: record.SignalPlay, Key: "play:" + at, ObservedAt: at, Data: json.RawMessage(`{}`)}); err != nil {
			t.Fatal(err)
		}
	}
	days, err := s.PlayDays(ctx, []int64{track})
	if err != nil || !slices.Equal(days[track], []string{"2026-11-14", "2026-11-20"}) {
		t.Fatalf("days = %v, %v", days, err)
	}
}
