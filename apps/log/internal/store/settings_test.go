package store_test

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/rule"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

const weighingField = "weighed"

type weighed func(w rule.Weighing) int64

func openStoreWeighing(t *testing.T, value weighed) (*store.Store, *sql.DB, int64) {
	t.Helper()
	ctx := context.Background()
	var measured int64
	s, d := openStoreProposing(t, rule.Proposer{
		Source:  measuringSource,
		Propose: func(context.Context, record.Queryer) ([]rule.Proposal, error) { return nil, nil },
		Measure: func(_ context.Context, _ record.Queryer, w rule.Weighing) ([]rule.Measure, error) {
			if measured == 0 {
				return nil, nil
			}
			return []rule.Measure{{ItemID: measured, Field: weighingField, Value: value(w)}}, nil
		},
	})
	album := record.Identity{Source: record.SourceSpotifyAlbum, ExternalID: "disc"}
	if err := s.PutClaim(ctx, album, map[string]any{"id": "disc", "name": "Discovery"}); err != nil {
		t.Fatal(err)
	}
	id, err := s.FindByIdentity(ctx, album.Source, album.ExternalID)
	if err != nil {
		t.Fatal(err)
	}
	measured = id
	return s, d, id
}

func weighedValue(t *testing.T, d *sql.DB, itemID int64) int64 {
	t.Helper()
	var value int64
	if err := d.QueryRow(`SELECT value FROM measure WHERE item_id = ? AND source = ? AND field = ?`, itemID, measuringSource, weighingField).Scan(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

func albumKind(t *testing.T) kind.Kind {
	t.Helper()
	album, known := kind.Get(kind.Album)
	if !known {
		t.Fatal("no album kind")
	}
	return album
}

func TestSettingAHalfLifeWeighsAgain(t *testing.T) {
	ctx := context.Background()
	s, d, id := openStoreWeighing(t, func(w rule.Weighing) int64 { return int64(w.HalfLives[kind.Album] / (24 * time.Hour)) })
	settings, err := s.KindSettings(ctx, albumKind(t))
	if err != nil {
		t.Fatal(err)
	}
	settings.Listening.HalfLifeDays = 30
	if _, err := s.SetKindSettings(ctx, albumKind(t), settings); err != nil {
		t.Fatal(err)
	}
	if got := weighedValue(t, d, id); got != 30 {
		t.Fatalf("half-life read by the measure = %d days, want 30", got)
	}
}

func TestEachProposeWeighsAtItsOwnTime(t *testing.T) {
	ctx := context.Background()
	s, d, id := openStoreWeighing(t, func(w rule.Weighing) int64 { return w.Now.UnixNano() })
	weighedAt := func() int64 {
		t.Helper()
		before := time.Now().UnixNano()
		if err := s.ProposeAll(ctx); err != nil {
			t.Fatal(err)
		}
		got := weighedValue(t, d, id)
		if got < before {
			t.Fatalf("weighed at %d, before the propose at %d", got, before)
		}
		return got
	}
	first := weighedAt()
	time.Sleep(10 * time.Millisecond)
	if second := weighedAt(); second <= first {
		t.Fatalf("the second propose weighed at %d, not after the first at %d", second, first)
	}
}

func TestKindDefaultsAreNotSharedBetweenReads(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	first, err := s.KindSettings(ctx, albumKind(t))
	if err != nil {
		t.Fatal(err)
	}
	first.Listening.HalfLifeDays = 7
	again, err := s.KindSettings(ctx, albumKind(t))
	if err != nil {
		t.Fatal(err)
	}
	if again.Listening.HalfLifeDays != 365 {
		t.Errorf("a second read has half-life %d days", again.Listening.HalfLifeDays)
	}
	if got := albumKind(t).DefaultListening.HalfLifeDays; got != 365 {
		t.Errorf("the kind's default became %d days", got)
	}
}

func TestOnlyKindsThatListenHaveAHalfLife(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	movie, _ := kind.Get("movie")
	movieSettings, err := s.KindSettings(ctx, movie)
	if err != nil {
		t.Fatal(err)
	}
	if movieSettings.Listening != nil {
		t.Errorf("a movie reads a half-life: %+v", movieSettings.Listening)
	}
	movieSettings.Listening = &kind.ListeningSettings{HalfLifeDays: 30}
	if _, err := s.SetKindSettings(ctx, movie, movieSettings); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("a movie took a half-life: %v", err)
	}
	albumSettings, err := s.KindSettings(ctx, albumKind(t))
	if err != nil {
		t.Fatal(err)
	}
	albumSettings.Listening.HalfLifeDays = 0
	if _, err := s.SetKindSettings(ctx, albumKind(t), albumSettings); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("an album took a half-life of 0 days: %v", err)
	}
}

func TestBandFloorsAreNeverNegative(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	settings, err := s.KindSettings(ctx, albumKind(t))
	if err != nil {
		t.Fatal(err)
	}
	settings.Listening.BandFloors[kind.Seldom] = -1
	if _, err := s.SetKindSettings(ctx, albumKind(t), settings); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("an album took a floor of -1: %v", err)
	}
}

func TestListeningSavedBeforeBandsReadsTheDefaultFloors(t *testing.T) {
	ctx := context.Background()
	s, d := openStoreProposing(t)
	if _, err := d.Exec(`INSERT INTO setting (key, value) VALUES ('kind:album', '{"title":"albums","listening":{"halfLifeDays":30}}')`); err != nil {
		t.Fatal(err)
	}
	settings, err := s.KindSettings(ctx, albumKind(t))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := settings.Listening.BandFloors, albumKind(t).DefaultListening.BandFloors; got != want || settings.Listening.HalfLifeDays != 30 {
		t.Errorf("listening = %+v, want half-life 30 and floors %v", settings.Listening, want)
	}
}

func TestListedPlaysCountedSavedAsBackToBackPlaysReadsAsPlays(t *testing.T) {
	ctx := context.Background()
	s, d := openStoreProposing(t)
	if _, err := d.Exec(`INSERT INTO setting (key, value) VALUES ('kind:album', '{"title":"albums","listedPlaysCounted":"back_to_back_plays"}')`); err != nil {
		t.Fatal(err)
	}
	settings, err := s.KindSettings(ctx, albumKind(t))
	if err != nil {
		t.Fatal(err)
	}
	if settings.ListedPlaysCounted != kind.FieldPlays {
		t.Errorf("listed plays counted = %q, want %q", settings.ListedPlaysCounted, kind.FieldPlays)
	}
}

func TestTheTimelineDefaultViewIsOnlyForKindsThatListen(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	albumSettings, err := s.KindSettings(ctx, albumKind(t))
	if err != nil {
		t.Fatal(err)
	}
	albumSettings.DefaultView = store.TimelineView
	if _, err := s.SetKindSettings(ctx, albumKind(t), albumSettings); err != nil {
		t.Errorf("an album refused the timeline view: %v", err)
	}
	movie, _ := kind.Get(kind.Movie)
	movieSettings, err := s.KindSettings(ctx, movie)
	if err != nil {
		t.Fatal(err)
	}
	movieSettings.DefaultView = store.TimelineView
	if _, err := s.SetKindSettings(ctx, movie, movieSettings); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("a movie took the timeline view: %v", err)
	}
}

func TestAFieldCanMakeTheBylineButTheStatusCannot(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	book, _ := kind.Get(kind.Book)
	settings, err := s.KindSettings(ctx, book)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(settings.StatusUses, kind.BylineUse) {
		t.Errorf("status uses = %v, want no byline", settings.StatusUses)
	}
	settings.FieldUses["authors"] = []kind.FieldUse{kind.BylineUse}
	saved, err := s.SetKindSettings(ctx, book, settings)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(saved.FieldUses["authors"], []kind.FieldUse{kind.BylineUse}) {
		t.Errorf("authors uses = %v, want byline", saved.FieldUses["authors"])
	}
	saved.StatusUses = append(saved.StatusUses, kind.BylineUse)
	if _, err := s.SetKindSettings(ctx, book, saved); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("the status became a byline: %v", err)
	}
}
