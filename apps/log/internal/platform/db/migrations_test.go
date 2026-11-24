package db

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
)

const (
	lastNumberScoreVersion = 6
	lastPerKindAxesVersion = 7
	lastMomentsVersion     = 8
	lastBeforeStatusSetBy  = 10
	lastWithThings         = 12
	lastWithEveryArtistBy  = 16
	lastBeforeLayers       = 18
	lastBeforeTopLists     = 21
)

func openAt(t *testing.T, version int) *sql.DB {
	t.Helper()
	d, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "log.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	d.SetMaxOpenConns(singleWriter)
	t.Cleanup(func() { d.Close() })
	if err := MigrateUpTo(context.Background(), d, version); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestNumberScoresBecomeDivisionsAndRanks(t *testing.T) {
	ctx := context.Background()
	d := openAt(t, lastNumberScoreVersion)
	if _, err := d.ExecContext(ctx, `
		INSERT INTO item (id, kind, slug) VALUES
			(1, 'game', 'hades'), (2, 'game', 'celeste'), (3, 'game', 'outer-wilds'),
			(4, 'game', 'wallpaper'), (5, 'game', 'fez'), (6, 'thing', 'walk');
		INSERT INTO entry (item_id, status) VALUES
			(1, 'finished'), (2, 'finished'), (3, 'finished'), (4, 'dismissed'), (5, 'played'), (6, 'seen');
		INSERT INTO claim (item_id, source, external_id, data) VALUES
			(1, 'steam', '1', '{"playtime_forever": 3000}'),
			(2, 'steam', '2', '{"playtime_forever": 9000}');
		INSERT INTO score (item_id, axis, value) VALUES
			(1, 'enjoyment', 92), (2, 'enjoyment', 92), (3, 'enjoyment', 95),
			(4, 'enjoyment', 80), (5, 'enjoyment', 60), (5, 'quality', 81), (6, 'enjoyment', 79);
		INSERT INTO moment (id, item_id, at) VALUES (1, 1, '2024-01-01');
		INSERT INTO moment_score (moment_id, axis, value) VALUES (1, 'enjoyment', 97);
		INSERT INTO ranking (id, slug, name) VALUES (1, 'best', 'best');`); err != nil {
		t.Fatal(err)
	}
	if err := MigrateUpTo(ctx, d, lastPerKindAxesVersion); err != nil {
		t.Fatal(err)
	}

	type spot struct {
		division string
		position sql.NullInt64
	}
	want := map[[2]string]spot{
		{"outer-wilds", "enjoyment"}: {"loved", sql.NullInt64{Int64: 0, Valid: true}},
		{"celeste", "enjoyment"}:     {"loved", sql.NullInt64{Int64: 1, Valid: true}},
		{"hades", "enjoyment"}:       {"loved", sql.NullInt64{Int64: 2, Valid: true}},
		{"fez", "enjoyment"}:         {"meh", sql.NullInt64{Int64: 0, Valid: true}},
		{"fez", "quality"}:           {"great", sql.NullInt64{}},
		{"walk", "enjoyment"}:        {"liked", sql.NullInt64{Int64: 0, Valid: true}},
	}
	rows, err := d.QueryContext(ctx, `SELECT i.slug, s.axis, s.division, s.position FROM score s JOIN item i ON i.id = s.item_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[[2]string]spot{}
	for rows.Next() {
		var slug, axis string
		var s spot
		if err := rows.Scan(&slug, &axis, &s.division, &s.position); err != nil {
			t.Fatal(err)
		}
		got[[2]string{slug, axis}] = s
	}
	if len(got) != len(want) {
		t.Errorf("scores = %v, want %v", got, want)
	}
	for key, w := range want {
		if got[key] != w {
			t.Errorf("%v = %+v, want %+v", key, got[key], w)
		}
	}
	var archived int
	d.QueryRowContext(ctx, `SELECT count(*) FROM number_score_archive`).Scan(&archived)
	if archived != 7 {
		t.Errorf("archived %d old scores, want 7", archived)
	}
	for _, gone := range []string{"ranking", "ranking_tier", "placement", "moment_score"} {
		var tables int
		d.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, gone).Scan(&tables)
		if tables != 0 {
			t.Errorf("table %s survived", gone)
		}
	}
}

func TestDivisionsBecomeTiersOnSharedAxes(t *testing.T) {
	ctx := context.Background()
	d := openAt(t, lastPerKindAxesVersion)
	if _, err := d.ExecContext(ctx, `
		INSERT INTO item (id, kind, slug) VALUES (1, 'game', 'hades'), (2, 'game', 'celeste'), (3, 'thing', 'walk');
		INSERT INTO entry (item_id, status) VALUES (1, 'finished'), (2, 'finished'), (3, 'seen');
		INSERT INTO score (item_id, axis, division, position) VALUES
			(1, 'enjoyment', 'loved', 1), (2, 'enjoyment', 'loved', 0), (1, 'quality', 'broken', NULL), (3, 'enjoyment', 'meh', 0);
		INSERT INTO setting (key, value) VALUES
			('kind:game', '{"statusesShown":["finished"],"axisLabels":{"enjoyment":"nautinto","quality":"laatu"},"divisions":{"enjoyment":[]}}'),
			('kind:thing', '{"statusesShown":["seen"],"axisLabels":{"quality":"quality"}}');`); err != nil {
		t.Fatal(err)
	}
	if err := MigrateUpTo(ctx, d, lastWithThings); err != nil {
		t.Fatal(err)
	}

	want := map[[2]string]string{
		{"hades", "prestige"}:   "s 1",
		{"celeste", "prestige"}: "s 0",
		{"hades", "quality"}:    "d ",
		{"walk", "prestige"}:    "c 0",
	}
	rows, err := d.QueryContext(ctx, `SELECT i.slug, s.axis, s.division || ' ' || coalesce(s.position, '') FROM score s JOIN item i ON i.id = s.item_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[[2]string]string{}
	for rows.Next() {
		var slug, axis, spot string
		if err := rows.Scan(&slug, &axis, &spot); err != nil {
			t.Fatal(err)
		}
		got[[2]string{slug, axis}] = spot
	}
	if len(got) != len(want) {
		t.Errorf("scores = %v, want %v", got, want)
	}
	for key, w := range want {
		if got[key] != w {
			t.Errorf("%v = %q, want %q", key, got[key], w)
		}
	}

	settings := map[string]string{}
	all, err := d.QueryContext(ctx, `SELECT key, value FROM setting`)
	if err != nil {
		t.Fatal(err)
	}
	defer all.Close()
	for all.Next() {
		var key, value string
		if err := all.Scan(&key, &value); err != nil {
			t.Fatal(err)
		}
		settings[key] = value
	}
	if settings["kind:game"] != `{"statusesShown":["finished"],"axes":["prestige","quality"]}` {
		t.Errorf("game settings = %s", settings["kind:game"])
	}
	if settings["kind:thing"] != `{"statusesShown":["seen"],"axes":["prestige","quality"]}` {
		t.Errorf("thing settings = %s", settings["kind:thing"])
	}
	tiers := `[{"key":"s","name":"S"},{"key":"a","name":"A"},{"key":"b","name":"B"},{"key":"c","name":"C"},{"key":"d","name":"D"},{"key":"f","name":"F"}]`
	wantAxes := `[{"key":"prestige","name":"prestige","divisions":` + tiers + `},{"key":"quality","name":"laatu","divisions":` + tiers + `}]`
	if settings["axes"] != wantAxes {
		t.Errorf("axes = %s", settings["axes"])
	}
}

func TestShownMomentsBecomeProseAndAllAreArchived(t *testing.T) {
	ctx := context.Background()
	d := openAt(t, lastMomentsVersion)
	if _, err := d.ExecContext(ctx, `
		INSERT INTO item (id, kind, slug) VALUES (1, 'game', 'hades'), (2, 'game', 'celeste'), (3, 'game', 'fez');
		INSERT INTO entry (item_id, status) VALUES (1, 'finished'), (2, 'finished'), (3, 'finished');
		INSERT INTO moment (id, item_id, at, note, visibility) VALUES
			(1, 1, '2023-05-01', 'first run', 'inherit'),
			(2, 1, '2024-03-01', 'replayed, still great', 'inherit'),
			(3, 1, '2024-04-01', 'only for me', 'private'),
			(4, 2, '2022-01-01', 'secret', 'private'),
			(5, 3, '2021-01-01', '', 'inherit');
		INSERT INTO moment_ref (moment_id, item_id) VALUES (2, 2);`); err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, d); err != nil {
		t.Fatal(err)
	}

	want := map[string]string{
		"hades":   "**2024-03-01** replayed, still great\n\n**2023-05-01** first run",
		"celeste": "",
		"fez":     "",
	}
	for slug, prose := range want {
		var got string
		if err := d.QueryRowContext(ctx, `SELECT e.prose FROM entry e JOIN item i ON i.id = e.item_id WHERE i.slug = ?`, slug).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != prose {
			t.Errorf("%s prose = %q, want %q", slug, got, prose)
		}
	}
	var archived, archivedRefs int
	d.QueryRowContext(ctx, `SELECT count(*) FROM moment_archive`).Scan(&archived)
	d.QueryRowContext(ctx, `SELECT count(*) FROM moment_ref_archive`).Scan(&archivedRefs)
	if archived != 5 || archivedRefs != 1 {
		t.Errorf("archived %d moments and %d refs, want 5 and 1", archived, archivedRefs)
	}
	for _, gone := range []string{"moment", "moment_ref"} {
		var n int
		d.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, gone).Scan(&n)
		if n != 0 {
			t.Errorf("table %s still exists", gone)
		}
	}
}

func TestUntriagedEntriesStartSetByTheSourceThatMadeThem(t *testing.T) {
	ctx := context.Background()
	d := openAt(t, lastBeforeStatusSetBy)
	if _, err := d.ExecContext(ctx, `
		INSERT INTO item (id, kind, slug) VALUES (1, 'game', 'hades'), (2, 'game', 'celeste'), (3, 'thing', 'walk'), (4, 'game', 'fez');
		INSERT INTO entry (item_id, status) VALUES (1, 'finished'), (2, 'untriaged'), (3, 'untriaged'), (4, 'untriaged');
		INSERT INTO claim (item_id, source, external_id, data, fetched_at) VALUES
			(1, 'steam', '1', '{}', '2024-01-01T00:00:00Z'),
			(2, 'igdb', '9', '{}', '2024-02-01T00:00:00Z'),
			(2, 'steam', '2', '{}', '2024-01-01T00:00:00Z'),
			(3, 'ap', NULL, '{}', '2024-01-01T00:00:00Z'),
			(4, 'ap', NULL, '{}', '2024-01-01T00:00:00Z'),
			(4, 'igdb', '8', '{}', '2024-03-01T00:00:00Z');`); err != nil {
		t.Fatal(err)
	}
	if err := MigrateUpTo(ctx, d, lastWithThings); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"hades": "ap", "celeste": "steam", "walk": "ap", "fez": "igdb"}
	for slug, setBy := range want {
		var got string
		if err := d.QueryRowContext(ctx, `SELECT status_set_by FROM entry JOIN item ON item.id = entry.item_id WHERE slug = ?`, slug).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != setBy {
			t.Errorf("%s set by %q, want %q", slug, got, setBy)
		}
	}
}

func TestThingsAreGone(t *testing.T) {
	ctx := context.Background()
	d := openAt(t, lastWithThings)
	if _, err := d.ExecContext(ctx, `
		INSERT INTO item (id, kind, slug) VALUES (1, 'game', 'hades'), (2, 'thing', 'walk');
		INSERT INTO entry (item_id, status) VALUES (1, 'finished'), (2, 'seen');
		INSERT INTO claim (item_id, source, data) VALUES (2, 'ap', '{"mood":"foggy"}');
		INSERT INTO setting (key, value) VALUES ('kind:game', '{}'), ('kind:thing', '{}');`); err != nil {
		t.Fatal(err)
	}
	if err := MigrateUpTo(ctx, d, lastBeforeLayers); err != nil {
		t.Fatal(err)
	}
	for _, left := range []struct{ what, query string }{
		{"items", `SELECT count(*) FROM item WHERE kind = 'thing'`},
		{"entries", `SELECT count(*) FROM entry WHERE item_id = 2`},
		{"claims", `SELECT count(*) FROM claim WHERE item_id = 2`},
		{"settings", `SELECT count(*) FROM setting WHERE key = 'kind:thing'`},
	} {
		var n int
		if err := d.QueryRowContext(ctx, left.query).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Errorf("%d thing %s left", n, left.what)
		}
	}
	var games int
	d.QueryRowContext(ctx, `SELECT count(*) FROM item WHERE kind = 'game'`).Scan(&games)
	if games != 1 {
		t.Errorf("games = %d", games)
	}
}

func TestOnlyTheFirstCreditedArtistStaysBy(t *testing.T) {
	ctx := context.Background()
	d := openAt(t, lastWithEveryArtistBy)
	if _, err := d.ExecContext(ctx, `
		INSERT INTO item (id, kind, slug) VALUES
			(1, 'album', 'collab'), (2, 'artist', 'a'), (3, 'artist', 'b'),
			(4, 'album', 'hits'), (5, 'artist', 'various-artists'), (6, 'artist', 'c'),
			(7, 'album', 'unclaimed');
		INSERT INTO claim (item_id, source, external_id, data) VALUES
			(1, 'spotify-album', 'AB', '{"id":"AB","artists":[{"id":"A"},{"id":"B"}]}'),
			(2, 'spotify-artist', 'A', '{"id":"A"}'),
			(3, 'spotify-artist', 'B', '{"id":"B"}'),
			(4, 'spotify-album', 'H', '{"id":"H","artists":[{"id":"0LyfQWJT6nXafLPZqxe9Of"},{"id":"C"}]}'),
			(5, 'spotify-artist', '0LyfQWJT6nXafLPZqxe9Of', '{"id":"0LyfQWJT6nXafLPZqxe9Of"}'),
			(6, 'spotify-artist', 'C', '{"id":"C"}');
		INSERT INTO relation (from_id, type, to_id) VALUES
			(1, 'by', 2), (1, 'by', 3), (4, 'by', 5), (4, 'by', 6), (7, 'by', 2);`); err != nil {
		t.Fatal(err)
	}
	if err := MigrateUpTo(ctx, d, lastBeforeLayers); err != nil {
		t.Fatal(err)
	}
	rows, err := d.QueryContext(ctx, `SELECT from_id || ' ' || type || ' ' || to_id FROM relation ORDER BY from_id, to_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var r string
		if err := rows.Scan(&r); err != nil {
			t.Fatal(err)
		}
		got = append(got, r)
	}
	want := []string{"1 by 2", "1 with 3", "4 with 5", "4 with 6", "7 by 2"}
	if strings.Join(got, ", ") != strings.Join(want, ", ") {
		t.Errorf("relations = %v, want %v", got, want)
	}
}

func TestAnAlbumClaimWithoutArtistsKeepsItsRelations(t *testing.T) {
	ctx := context.Background()
	d := openAt(t, lastWithEveryArtistBy)
	if _, err := d.ExecContext(ctx, `
		INSERT INTO item (id, kind, slug) VALUES (1, 'album', 'bare'), (2, 'artist', 'a'), (3, 'artist', 'b');
		INSERT INTO claim (item_id, source, external_id, data) VALUES
			(1, 'spotify-album', 'N', '{"id":"N"}'),
			(2, 'spotify-artist', 'A', '{"id":"A"}'),
			(3, 'spotify-artist', 'B', '{"id":"B"}');
		INSERT INTO relation (from_id, type, to_id) VALUES (1, 'by', 2), (1, 'by', 3);`); err != nil {
		t.Fatal(err)
	}
	if err := MigrateUpTo(ctx, d, lastBeforeLayers); err != nil {
		t.Fatal(err)
	}
	var withs int
	if err := d.QueryRowContext(ctx, `SELECT count(*) FROM relation WHERE type <> 'by'`).Scan(&withs); err != nil {
		t.Fatal(err)
	}
	if withs != 0 {
		t.Errorf("%d relations rewritten for an album claim without artists", withs)
	}
}

func seedOldTopLists(t *testing.T, d *sql.DB) {
	t.Helper()
	if _, err := d.ExecContext(context.Background(), `
		INSERT INTO record_observation (id, about_source, about_external_id, source, signal, key, observed_at, data) VALUES
			(1, 'spotify-album', 'A2', 'spotify', 'top-track', 'top-track:long_term:2026-01-01:T2', '2026-01-01T06:00:09Z', '{"range":"long_term","rank":2,"day":"2026-01-01","trackId":"T2","trackName":"two"}'),
			(2, 'spotify-album', 'A1', 'spotify', 'top-track', 'top-track:long_term:2026-01-01:T1', '2026-01-01T06:00:01Z', '{"range":"long_term","rank":1,"day":"2026-01-01","trackId":"T1","trackName":"one"}'),
			(3, 'spotify-album', 'A1', 'spotify', 'top-track', 'top-track:long_term:2026-01-02:T1', '2026-01-02T06:00:00Z', '{"range":"long_term","rank":1,"day":"2026-01-02","trackId":"T1","trackName":"one"}'),
			(4, 'spotify-album', 'A2', 'spotify', 'top-track', 'top-track:long_term:2026-01-02:T2', '2026-01-02T06:00:00Z', '{"range":"long_term","rank":2,"day":"2026-01-02","trackId":"T2","trackName":"two"}'),
			(5, 'spotify-album', 'A2', 'spotify', 'top-track', 'top-track:long_term:2026-01-03:T2', '2026-01-03T06:00:00Z', '{"range":"long_term","rank":1,"day":"2026-01-03","trackId":"T2","trackName":"two"}'),
			(6, 'spotify-album', 'A1', 'spotify', 'top-track', 'top-track:long_term:2026-01-03:T1', '2026-01-03T06:00:00Z', '{"range":"long_term","rank":2,"day":"2026-01-03","trackId":"T1","trackName":"one"}'),
			(7, 'spotify-artist', 'R2', 'spotify', 'top-artist', 'top-artist:short_term:2026-01-01:R2', '2026-01-01T06:00:00Z', '{"range":"short_term","rank":2,"day":"2026-01-01"}'),
			(8, 'spotify-artist', 'R1', 'spotify', 'top-artist', 'top-artist:short_term:2026-01-01:R1', '2026-01-01T06:00:00Z', '{"range":"short_term","rank":1,"day":"2026-01-01"}'),
			(9, 'spotify', 'top-artists-listed:short_term', 'spotify', 'top-artists-listed', 'top-artists-listed:short_term:2026-01-01', '2026-01-01T06:00:00Z', '{"range":"short_term","day":"2026-01-01","count":2}'),
			(10, 'spotify', 'top-artists-listed:short_term', 'spotify', 'top-artists-listed', 'top-artists-listed:short_term:2026-01-02', '2026-01-02T05:00:00Z', '{"range":"short_term","day":"2026-01-02","count":0}'),
			(11, 'spotify-album', 'A1', 'spotify', 'play', 'play:2026-01-02T10:00:00Z:T1', '2026-01-02T10:00:00Z', '{"trackId":"T1","trackName":"one","playedAt":"2026-01-02T10:00:00Z"}'),
			(12, 'spotify-album', 'A1', 'spotify', 'saved', 'saved:A1:2025-12-01T00:00:00Z', '2025-12-01T00:00:00Z', '{"addedAt":"2025-12-01T00:00:00Z"}');`); err != nil {
		t.Fatal(err)
	}
}

func observationsOf(t *testing.T, d *sql.DB, signal string) []string {
	t.Helper()
	rows, err := d.QueryContext(context.Background(), `
		SELECT about_source || ':' || about_external_id || ' ' || key || ' ' || observed_at || ' ' || data
		FROM record_observation WHERE source = 'spotify' AND signal = ? ORDER BY key`, signal)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var row string
		if err := rows.Scan(&row); err != nil {
			t.Fatal(err)
		}
		got = append(got, row)
	}
	return got
}

func TestMigration0022PacksTopLists(t *testing.T) {
	ctx := context.Background()
	d := openAt(t, lastBeforeTopLists)
	seedOldTopLists(t, d)
	if err := migrate(ctx, d); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		signal string
		want   []string
	}{
		{"top-track-list", []string{
			`spotify:top-track-list:long_term top-track-list:long_term:2026-01-01 2026-01-01T06:00:01Z {"range":"long_term","day":"2026-01-01","depth":"all","entries":[{"track":"T1","album":"A1"},{"track":"T2","album":"A2"}]}`,
			`spotify:top-track-list:long_term top-track-list:long_term:2026-01-03 2026-01-03T06:00:00Z {"range":"long_term","day":"2026-01-03","depth":"all","entries":[{"track":"T2","album":"A2"},{"track":"T1","album":"A1"}]}`,
		}},
		{"top-artist-list", []string{
			`spotify:top-artist-list:short_term top-artist-list:short_term:2026-01-01 2026-01-01T06:00:00Z {"range":"short_term","day":"2026-01-01","depth":"all","entries":["R1","R2"]}`,
			`spotify:top-artist-list:short_term top-artist-list:short_term:2026-01-02 2026-01-02T05:00:00Z {"range":"short_term","day":"2026-01-02","depth":"all","entries":[]}`,
		}},
		{"top-lists-checked", []string{
			`spotify:top-lists-checked top-lists-checked:2026-01-01 2026-01-01T06:00:00Z {"day":"2026-01-01"}`,
			`spotify:top-lists-checked top-lists-checked:2026-01-02 2026-01-02T05:00:00Z {"day":"2026-01-02"}`,
			`spotify:top-lists-checked top-lists-checked:2026-01-03 2026-01-03T06:00:00Z {"day":"2026-01-03"}`,
		}},
		{"play", []string{
			`spotify-track-id:T1 play:2026-01-02T10:00:00Z:T1 2026-01-02T10:00:00Z {"trackId":"T1","trackName":"one","playedAt":"2026-01-02T10:00:00Z","albumId":"A1"}`,
		}},
		{"saved", []string{
			`spotify-album:A1 saved:A1:2025-12-01T00:00:00Z 2025-12-01T00:00:00Z {"addedAt":"2025-12-01T00:00:00Z"}`,
		}},
		{"top-track", nil},
		{"top-artist", nil},
		{"top-artists-listed", nil},
	} {
		got := observationsOf(t, d, c.signal)
		if strings.Join(got, "\n") != strings.Join(c.want, "\n") {
			t.Errorf("%s =\n%s\nwant\n%s", c.signal, strings.Join(got, "\n"), strings.Join(c.want, "\n"))
		}
	}
}

func TestMigration0022KeepsAHoleWhereAPlaceHadNoRow(t *testing.T) {
	ctx := context.Background()
	d := openAt(t, lastBeforeTopLists)
	if _, err := d.ExecContext(ctx, `
		INSERT INTO record_observation (about_source, about_external_id, source, signal, key, observed_at, data) VALUES
			('spotify-album', 'A4', 'spotify', 'top-track', 'top-track:short_term:2026-01-01:T4', '2026-01-01T06:00:00Z', '{"range":"short_term","rank":4,"day":"2026-01-01","trackId":"T4"}'),
			('spotify-album', 'A1', 'spotify', 'top-track', 'top-track:short_term:2026-01-01:T1', '2026-01-01T06:00:00Z', '{"range":"short_term","rank":1,"day":"2026-01-01","trackId":"T1"}'),
			('spotify-album', 'A2', 'spotify', 'top-track', 'top-track:short_term:2026-01-01:T2', '2026-01-01T06:00:00Z', '{"range":"short_term","rank":2,"day":"2026-01-01","trackId":"T2"}');`); err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, d); err != nil {
		t.Fatal(err)
	}
	got := observationsOf(t, d, "top-track-list")
	want := `spotify:top-track-list:short_term top-track-list:short_term:2026-01-01 2026-01-01T06:00:00Z {"range":"short_term","day":"2026-01-01","depth":"all","entries":[{"track":"T1","album":"A1"},{"track":"T2","album":"A2"},null,{"track":"T4","album":"A4"}]}`
	if strings.Join(got, "\n") != want {
		t.Errorf("top-track-list =\n%s\nwant\n%s", strings.Join(got, "\n"), want)
	}
}

func TestMigration0022RefusesRowsItCannotPlace(t *testing.T) {
	for _, c := range []struct {
		name string
		row  string
	}{
		{"a top track without a rank", `('spotify-album', 'A3', 'spotify', 'top-track', 'top-track:long_term:2026-01-04:T3', '2026-01-04T06:00:00Z', '{"range":"long_term","day":"2026-01-04","trackId":"T3"}')`},
		{"a second top track at the same rank", `('spotify-album', 'A3', 'spotify', 'top-track', 'top-track:long_term:2026-01-01:T3', '2026-01-01T06:00:00Z', '{"range":"long_term","rank":1,"day":"2026-01-01","trackId":"T3"}')`},
		{"a top track about an artist", `('spotify-artist', 'R3', 'spotify', 'top-track', 'top-track:long_term:2026-01-01:T3', '2026-01-01T06:00:00Z', '{"range":"long_term","rank":3,"day":"2026-01-01","trackId":"T3"}')`},
		{"a top artist about an album", `('spotify-album', 'A3', 'spotify', 'top-artist', 'top-artist:short_term:2026-01-01:A3', '2026-01-01T06:00:00Z', '{"range":"short_term","rank":3,"day":"2026-01-01"}')`},
		{"a play about something other than an album", `('spotify-track-id', 'T3', 'spotify', 'play', 'play:2026-01-03T10:00:00Z:T3', '2026-01-03T10:00:00Z', '{"trackId":"T3","playedAt":"2026-01-03T10:00:00Z"}')`},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			d := openAt(t, lastBeforeTopLists)
			seedOldTopLists(t, d)
			if _, err := d.ExecContext(ctx, `
				INSERT INTO record_observation (about_source, about_external_id, source, signal, key, observed_at, data) VALUES `+c.row); err != nil {
				t.Fatal(err)
			}
			if err := migrate(ctx, d); err == nil {
				t.Fatalf("migrated %s", c.name)
			}
			var untouched int
			if err := d.QueryRowContext(ctx, `
				SELECT count(*) FROM record_observation
				WHERE signal IN ('top-track', 'top-artist', 'top-artists-listed', 'play', 'saved') AND about_source <> 'spotify-track-id' OR key = 'play:2026-01-03T10:00:00Z:T3'`).Scan(&untouched); err != nil {
				t.Fatal(err)
			}
			if untouched != 13 {
				t.Errorf("%d old rows left after a refused migration, want 13", untouched)
			}
		})
	}
}
