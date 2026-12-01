package store_test

import (
	"context"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/rule"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

func TestAListLeavesOutWhatWasPlayedLessThanItsFloor(t *testing.T) {
	ctx := context.Background()
	plays := map[int64]int64{}
	counter := rule.Proposer{
		Source:  measuringSource,
		Propose: func(context.Context, record.Queryer) ([]rule.Proposal, error) { return nil, nil },
		Measure: func(context.Context, record.Queryer) ([]rule.Measure, error) {
			measures := []rule.Measure{}
			for id, count := range plays {
				measures = append(measures, rule.Measure{ItemID: id, Field: kind.FieldPlays, Value: count})
			}
			return measures, nil
		},
	}
	s, _ := openStoreProposing(t, counter)
	public, listened := store.Public, kind.Listened
	for externalID, count := range map[string]int64{"often": 5, "once": 1} {
		album := record.Identity{Source: record.SourceSpotifyAlbum, ExternalID: externalID}
		if err := s.PutClaim(ctx, album, map[string]any{"id": externalID, "name": externalID}); err != nil {
			t.Fatal(err)
		}
		id, err := s.FindByIdentity(ctx, album.Source, album.ExternalID)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.ChangeEntry(ctx, id, store.EntryChange{Status: &listened, Visibility: &public}); err != nil {
			t.Fatal(err)
		}
		plays[id] = count
	}
	if err := s.ProposeAll(ctx); err != nil {
		t.Fatal(err)
	}
	albumKind, _ := kind.Get(kind.Album)
	settings, err := s.KindSettings(ctx, albumKind)
	if err != nil {
		t.Fatal(err)
	}
	settings.ListedFromPlays = 3
	if _, err := s.SetKindSettings(ctx, albumKind, settings); err != nil {
		t.Fatal(err)
	}
	listed, err := s.PublicItems(ctx, kind.Album, store.Listed, 10, 0)
	if err != nil || len(listed) != 1 || listed[0].Verdicts.Values[kind.FieldTitle] != "often" {
		t.Fatalf("listed %+v %v", listed, err)
	}
	if count, err := s.CountPublic(ctx, kind.Album, store.Listed); err != nil || count != 1 {
		t.Fatalf("listed count %d %v", count, err)
	}
	if count, err := s.CountPublic(ctx, kind.Album, store.Everything); err != nil || count != 2 {
		t.Fatalf("shown count %d %v", count, err)
	}
	movieKind, _ := kind.Get(kind.Movie)
	movies, err := s.KindSettings(ctx, movieKind)
	if err != nil {
		t.Fatal(err)
	}
	movies.ListedFromPlays = 3
	if _, err := s.SetKindSettings(ctx, movieKind, movies); err == nil {
		t.Fatal("a kind without plays took a plays floor")
	}
}
