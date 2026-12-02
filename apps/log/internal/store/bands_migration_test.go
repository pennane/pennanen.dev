package store_test

import (
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/platform/db"
)

const (
	lastBeforeBands = 24
	firstWithBands  = 25
)

func TestMigration0025ReadsListeningThroughBands(t *testing.T) {
	ctx, d := openBeforeMeasures(t)
	if err := db.MigrateUpTo(ctx, d, lastBeforeBands); err != nil {
		t.Fatal(err)
	}
	divisions := `[{"key":"akuutti","name":"akuutti"},{"key":"vanha-kunnon","name":"vanha kunnon"},{"key":"vierailijana","name":"vierailijana"},{"key":"joskus","name":"joskus"},{"key":"harvoin","name":"harvoin"},{"key":"melua-datassa","name":"melua datassa"}]`
	stars := `{"key":"letterboxd-rating","name":"letterboxd rating","divisions":[{"key":"s","name":"S"},{"key":"a","name":"A"}],"reading":{"sort":"outside","source":"letterboxd-take","field":"rating","floors":[4.5,3]}}`
	if _, err := d.ExecContext(ctx, `INSERT OR REPLACE INTO setting (key, value) VALUES ('axes', ?)`,
		`[{"key":"prestige","name":"prestige","divisions":[{"key":"s","name":"S"}]},{"key":"listening-share","name":"listening share","divisions":`+divisions+`,"reading":{"sort":"activity","source":"spotify","field":"listening","floors":[95,70,50,35,15,0]}},`+stars+`]`); err != nil {
		t.Fatal(err)
	}
	if err := db.MigrateUpTo(ctx, d, firstWithBands); err != nil {
		t.Fatal(err)
	}
	assertRowsOf(t, d, `SELECT value FROM setting WHERE key = 'axes'`,
		`[{"key":"prestige","name":"prestige","divisions":[{"key":"s","name":"S"}]},{"key":"listening-share","name":"listening share","divisions":`+divisions+`,"reading":{"sort":"band","source":"spotify","field":"listens","floors":[]}},`+stars+`]`)
}
