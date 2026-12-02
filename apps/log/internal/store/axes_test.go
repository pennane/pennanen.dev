package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

const playtimeAxis = "playtime"

func tiers() []store.Division {
	return []store.Division{{Key: "s", Name: "S"}, {Key: "a", Name: "A"}, {Key: "f", Name: "F"}}
}

func playtimeReading(sort store.AxisSort) *store.Reading {
	return &store.Reading{
		Sort:   sort,
		Source: record.SourceSteam,
		Field:  "playtime_minutes",
		Floors: []float64{1000, 500, 1},
	}
}

func withAxis(t *testing.T, s *store.Store, axis store.Axis) {
	t.Helper()
	ctx := context.Background()
	axes, err := s.Axes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetAxes(ctx, append(axes, axis)); err != nil {
		t.Fatal(err)
	}
	game, _ := kind.Get("game")
	settings, err := s.KindSettings(ctx, game)
	if err != nil {
		t.Fatal(err)
	}
	settings.Axes = append(settings.Axes, axis.Key)
	if _, err := s.SetKindSettings(ctx, game, settings); err != nil {
		t.Fatal(err)
	}
}

func TestAnActivityAxisIsReadFromClaimsAndNeverSetByHand(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	withAxis(t, s, store.Axis{Key: playtimeAxis, Name: playtimeAxis, Divisions: tiers(), Reading: playtimeReading(store.ActivityAxis)})

	long, _ := s.CreateItemFromSource(ctx, "game", "Long", record.SourceSteam, "1", json.RawMessage(`{"appid":1,"playtime_forever":600}`))
	never, _ := s.CreateItemFromSource(ctx, "game", "Never", record.SourceSteam, "2", json.RawMessage(`{"appid":2,"playtime_forever":0}`))

	v, err := s.GetItem(ctx, long)
	if err != nil {
		t.Fatal(err)
	}
	if v.Entry.ReadScores[playtimeAxis] != "a" || v.Entry.Scores[playtimeAxis] != "" {
		t.Errorf("long: read %v own %v", v.Entry.ReadScores, v.Entry.Scores)
	}
	if v.Entry.EveryScore()[playtimeAxis] != "a" {
		t.Errorf("every score: %v", v.Entry.EveryScore())
	}
	if v, _ := s.GetItem(ctx, never); len(v.Entry.ReadScores) != 0 {
		t.Errorf("below every floor still scored: %v", v.Entry.ReadScores)
	}

	err = s.ChangeEntry(ctx, long, store.EntryChange{Scores: map[string]*string{playtimeAxis: ptr("s")}})
	if !errors.Is(err, store.ErrInvalid) {
		t.Errorf("set a crowd score by hand: %v", err)
	}
}

func TestReadingsMustBeWhole(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	axes, _ := s.Axes(ctx)

	backwards := playtimeReading(store.OutsideAxis)
	backwards.Floors[0] = 1
	cases := map[string]store.Axes{
		"floors that rise": append(axes, store.Axis{Key: playtimeAxis, Name: playtimeAxis, Divisions: tiers(), Reading: backwards}),
		"own as a sort":    append(axes, store.Axis{Key: playtimeAxis, Name: playtimeAxis, Divisions: tiers(), Reading: playtimeReading(store.OwnAxis)}),
		"a missing floor": append(axes, store.Axis{Key: playtimeAxis, Name: playtimeAxis, Divisions: append(tiers(), store.Division{Key: "z", Name: "Z"}),
			Reading: playtimeReading(store.ActivityAxis)}),
		"a source no kind has": append(axes, store.Axis{Key: "stars", Name: "stars", Divisions: tiers(),
			Reading: &store.Reading{Sort: store.OutsideAxis, Source: "letterboxd", Field: "rating", Floors: []float64{4, 3, 0.5}}}),
		"a take read as the crowd": append(axes, store.Axis{Key: "stars", Name: "stars", Divisions: tiers(),
			Reading: &store.Reading{Sort: store.CrowdAxis, Source: record.SourceLetterboxdTake, Field: "rating", Floors: []float64{4, 3, 0.5}}}),
	}
	for name, candidate := range cases {
		if _, err := s.SetAxes(ctx, candidate); !errors.Is(err, store.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}

	readPrestige := append(store.Axes{}, axes...)
	readPrestige[0].Divisions = tiers()
	readPrestige[0].Reading = playtimeReading(store.ActivityAxis)
	if _, err := s.SetAxes(ctx, readPrestige); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("prestige read from a source: %v", err)
	}
}

func TestAnAxisScoredByHandIsNotReadFromASource(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	withAxis(t, s, store.Axis{Key: playtimeAxis, Name: playtimeAxis, Divisions: tiers()})
	id, _ := s.CreateItem(ctx, "game", "Hades", nil)
	if err := s.ChangeEntry(ctx, id, store.EntryChange{Status: ptr("played"), Scores: map[string]*string{playtimeAxis: ptr("s")}}); err != nil {
		t.Fatal(err)
	}
	axes, _ := s.Axes(ctx)
	for i := range axes {
		if axes[i].Key == playtimeAxis {
			axes[i].Reading = playtimeReading(store.ActivityAxis)
		}
	}
	if _, err := s.SetAxes(ctx, axes); !errors.Is(err, store.ErrConflict) {
		t.Errorf("hand scores would vanish: %v", err)
	}
}

func TestAnOutsideAxisReadsApsRatingFromTheTake(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	axes, _ := s.Axes(ctx)
	stars := store.Axis{Key: "stars", Name: "stars", Divisions: tiers(),
		Reading: &store.Reading{Sort: store.OutsideAxis, Source: record.SourceLetterboxdTake, Field: "rating", Floors: []float64{4.5, 3, 0.5}}}
	if _, err := s.SetAxes(ctx, append(axes, stars)); err != nil {
		t.Fatal(err)
	}
	movie, _ := kind.Get("movie")
	settings, _ := s.KindSettings(ctx, movie)
	settings.Axes = append(settings.Axes, stars.Key)
	if _, err := s.SetKindSettings(ctx, movie, settings); err != nil {
		t.Fatal(err)
	}
	id, _ := s.CreateItem(ctx, "movie", "Stalker", nil)
	if err := putClaimOnItem(ctx, s, id, record.Identity{Source: record.SourceLetterboxdTake, ExternalID: "stalker"}, json.RawMessage(`{"rating":3.5}`)); err != nil {
		t.Fatal(err)
	}
	v, err := s.GetItem(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if v.Entry.ReadScores[stars.Key] != "a" {
		t.Errorf("3.5 stars read as %v", v.Entry.ReadScores)
	}
}

func TestAnAxisLeftOutOfTheListMustBeOneTheKindUses(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	movie, _ := kind.Get("movie")
	settings, _ := s.KindSettings(ctx, movie)
	settings.AxesWithoutColumns = []string{kind.Prestige}
	saved, err := s.SetKindSettings(ctx, movie, settings)
	if err != nil || !slices.Equal(saved.AxesWithoutColumns, []string{kind.Prestige}) {
		t.Fatalf("prestige left out of the list: %+v %v", saved, err)
	}
	settings.AxesWithoutColumns = []string{"nothing-here"}
	if _, err := s.SetKindSettings(ctx, movie, settings); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("an axis the kind doesn't use: %v", err)
	}
}

func TestPlaytimeIsActivityNotCrowd(t *testing.T) {
	s := openStore(t)
	axes, err := s.Axes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	axes = append(axes, store.Axis{Key: playtimeAxis, Name: playtimeAxis, Divisions: tiers(), Reading: playtimeReading(store.CrowdAxis)})
	if _, err := s.SetAxes(context.Background(), axes); !errors.Is(err, store.ErrInvalid) {
		t.Fatalf("crowd playtime axis: got %v, want invalid", err)
	}
}

func bandDivisions() []store.Division {
	return []store.Division{
		{Key: "akuutti", Name: "akuutti"}, {Key: "vanha-kunnon", Name: "vanha kunnon"}, {Key: "vierailijana", Name: "vierailijana"},
		{Key: "joskus", Name: "joskus"}, {Key: "harvoin", Name: "harvoin"}, {Key: "melua-datassa", Name: "melua datassa"},
	}
}

func bandAxis(divisions []store.Division) store.Axis {
	return store.Axis{Key: "listening-share", Name: "Listening share", Divisions: divisions, Reading: &store.Reading{Sort: store.BandAxis}}
}

func TestABandAxisReadsTheKindsBandFloors(t *testing.T) {
	ctx := context.Background()
	s, d := openStoreProposing(t)
	artist := record.Identity{Source: record.SourceSpotifyArtist, ExternalID: "X"}
	if err := s.PutClaim(ctx, artist, map[string]any{"id": "X", "name": "Xena"}); err != nil {
		t.Fatal(err)
	}
	id, err := s.FindByIdentity(ctx, artist.Source, artist.ExternalID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO measure (item_id, source, field, value) VALUES (?, ?, ?, 300000), (?, ?, ?, 19000)`,
		id, record.SourceSpotify, kind.FieldListens, id, record.SourceSpotify, kind.FieldRecentListens); err != nil {
		t.Fatal(err)
	}
	axis := bandAxis(bandDivisions())
	axes, err := s.Axes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetAxes(ctx, append(axes, axis)); err != nil {
		t.Fatal(err)
	}
	artistKind, _ := kind.Get(kind.Artist)
	settings, err := s.KindSettings(ctx, artistKind)
	if err != nil {
		t.Fatal(err)
	}
	settings.Axes = append(settings.Axes, axis.Key)
	if _, err := s.SetKindSettings(ctx, artistKind, settings); err != nil {
		t.Fatal(err)
	}
	if err := s.ChangeEntry(ctx, id, store.EntryChange{Status: ptr(kind.Listening)}); err != nil {
		t.Fatal(err)
	}
	bandRead := func() string {
		t.Helper()
		v, err := s.GetItem(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return v.Entry.ReadScores[axis.Key]
	}
	if got := bandRead(); got != "vanha-kunnon" {
		t.Errorf("300 plays in total, 19 lately read as %q", got)
	}
	settings.Listening.BandFloors[kind.OldFaithful] = 400
	if _, err := s.SetKindSettings(ctx, artistKind, settings); err != nil {
		t.Fatal(err)
	}
	if got := bandRead(); got != "vierailijana" {
		t.Errorf("with an old faithful floor of 400, read as %q", got)
	}
}

func TestABandAxisHasADivisionForEachBand(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	axes, err := s.Axes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetAxes(ctx, append(axes, bandAxis(bandDivisions()[:5]))); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("five divisions for six bands: %v", err)
	}
	axis := bandAxis(bandDivisions())
	axis.Reading.Floors = []float64{6, 5, 4, 3, 2, 1}
	saved, err := s.SetAxes(ctx, append(axes, axis))
	if err != nil {
		t.Fatal(err)
	}
	read, _ := saved.Find(axis.Key)
	want := store.Reading{Sort: store.BandAxis, Source: record.SourceSpotify, Field: kind.FieldListens, Floors: []float64{}}
	if !reflect.DeepEqual(*read.Reading, want) {
		t.Errorf("saved reading = %+v, want %+v", *read.Reading, want)
	}
}

func TestAStoredBandAxisWithTooFewDivisionsReadsNoScore(t *testing.T) {
	ctx := context.Background()
	s, d := openStoreProposing(t)
	artist := record.Identity{Source: record.SourceSpotifyArtist, ExternalID: "X"}
	if err := s.PutClaim(ctx, artist, map[string]any{"id": "X", "name": "Xena"}); err != nil {
		t.Fatal(err)
	}
	id, err := s.FindByIdentity(ctx, artist.Source, artist.ExternalID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT OR REPLACE INTO setting (key, value) VALUES ('axes', ?), ('kind:artist', '{"title":"artists","axes":["prestige","listening-share"]}')`,
		`[{"key":"prestige","name":"prestige","divisions":[{"key":"s","name":"S"}]},{"key":"listening-share","name":"listening share","divisions":[{"key":"a","name":"A"}],"reading":{"sort":"band","source":"spotify","field":"listens","floors":[]}}]`); err != nil {
		t.Fatal(err)
	}
	if err := s.ChangeEntry(ctx, id, store.EntryChange{Status: ptr(kind.Listening)}); err != nil {
		t.Fatal(err)
	}
	v, err := s.GetItem(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if got, read := v.Entry.ReadScores["listening-share"]; read {
		t.Errorf("a band axis with one division read %q", got)
	}
}
