package db_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/platform/db"
)

func TestReadOnlyOpenReadsButNeverWrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log.db")
	writable, err := db.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	writable.Close()

	readOnly, err := db.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer readOnly.Close()
	if _, err := readOnly.Exec("CREATE TABLE intruder (id INTEGER)"); err == nil {
		t.Fatal("a read-only open accepted a write")
	}
}

func TestReadOnlyOpenFailsWhenThereIsNoDatabase(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "absent.db")
	if _, err := db.OpenReadOnly(missing); err == nil {
		t.Fatal("opened a database that does not exist")
	}
}
