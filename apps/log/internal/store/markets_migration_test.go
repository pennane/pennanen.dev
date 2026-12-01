package store_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"slices"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/platform/db"
)

const (
	lastWithMarkets  = 22
	firstWithoutThem = 23
)

func TestStoredSpotifyClaimsLoseTheirMarketsAndKeepTheRest(t *testing.T) {
	ctx := context.Background()
	d, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "log.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	d.SetMaxOpenConns(1)
	t.Cleanup(func() { d.Close() })
	if err := db.MigrateUpTo(ctx, d, lastWithMarkets); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO record_claim (source, external_id, data, fetched_at, changed_at) VALUES
		('spotify-album', 'A', '{"available_markets":["FI"],"id":"A","tracks":{"items":[{"available_markets":["SE"],"id":"a1"}],"total":1}}', 't', 't'),
		('spotify-album', 'S', '{"available_markets":["FI"],"id":"S"}', 't', 't'),
		('spotify-track', 'ISRC', '{"album":{"available_markets":["FI"],"id":"A"},"available_markets":["FI"],"id":"a1"}', 't', 't'),
		('steam', '1', '{"available_markets":["FI"]}', 't', 't')`); err != nil {
		t.Fatal(err)
	}
	if err := db.MigrateUpTo(ctx, d, firstWithoutThem); err != nil {
		t.Fatal(err)
	}
	got := rowsOf(t, d, `SELECT external_id || ' ' || data || ' ' || coalesce(json_type(data, '$.tracks.items'), '-') FROM record_claim ORDER BY source, external_id`)
	want := []string{
		`A {"id":"A","tracks":{"items":[{"id":"a1"}],"total":1}} array`,
		`S {"id":"S"} -`,
		`ISRC {"album":{"id":"A"},"id":"a1"} -`,
		`1 {"available_markets":["FI"]} -`,
	}
	if !slices.Equal(got, want) {
		t.Fatalf("claims\n%v\nwant\n%v", got, want)
	}
}
