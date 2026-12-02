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
	lastWithUnreadSpotify  = 25
	firstWithoutUnreadOnes = 26
)

func TestStoredSpotifyClaimsLoseWhatNoReaderReads(t *testing.T) {
	ctx := context.Background()
	d, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "log.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	d.SetMaxOpenConns(1)
	t.Cleanup(func() { d.Close() })
	if err := db.MigrateUpTo(ctx, d, lastWithUnreadSpotify); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO record_claim (source, external_id, data, fetched_at, changed_at) VALUES
		('spotify-artist', 'R', '{"external_urls":{"spotify":"s"},"followers":{"href":null,"total":3},"href":"h","id":"R","uri":"u"}', 't', 't'),
		('spotify-track', 'ISRC', '{"album":{"artists":[{"href":"h","id":"R"}],"href":"h","id":"A","uri":"u"},"artists":[{"external_urls":{"spotify":"s"},"id":"R"}],"href":"h","id":"a1","preview_url":"p","uri":"u"}', 't', 't'),
		('spotify-album', 'A', '{"artists":[{"href":"h","id":"R","uri":"u"}],"external_urls":{"spotify":"s"},"id":"A","tracks":{"href":"h","items":[{"artists":[{"href":"h","id":"R"}],"href":"h","id":"a1","linked_from":{"href":"h","id":"o"},"preview_url":"p"}],"total":1}}', 't', 't'),
		('spotify-album', 'S', '{"href":"h","id":"S"}', 't', 't'),
		('steam', '1', '{"href":"h"}', 't', 't')`); err != nil {
		t.Fatal(err)
	}
	if err := db.MigrateUpTo(ctx, d, firstWithoutUnreadOnes); err != nil {
		t.Fatal(err)
	}
	got := rowsOf(t, d, `SELECT external_id || ' ' || data FROM record_claim ORDER BY source, external_id`)
	want := []string{
		`A {"artists":[{"id":"R"}],"id":"A","tracks":{"items":[{"artists":[{"id":"R"}],"id":"a1","linked_from":{"id":"o"}}],"total":1}}`,
		`S {"id":"S"}`,
		`R {"followers":{"total":3},"id":"R"}`,
		`ISRC {"album":{"artists":[{"id":"R"}],"id":"A"},"artists":[{"id":"R"}],"id":"a1"}`,
		`1 {"href":"h"}`,
	}
	if !slices.Equal(got, want) {
		t.Fatalf("claims\n%v\nwant\n%v", got, want)
	}
}
