package api_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

func TestAWorkIsNoKindOfItsOwnToAnyone(t *testing.T) {
	srv, d := newServerWithDB(t)
	st := store.Open(d)
	if _, err := knowItem(t.Context(), st, record.Identity{Source: record.SourceBookWork, ExternalID: "w1"}, reading.BookWork{Title: "Hidden Work"}); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"/admin/kinds", "/admin/settings", "/public/presentation"} {
		code, body := call(t, srv, "GET", path, token, "")
		if code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, code, body)
		}
		if strings.Contains(body, `"work"`) {
			t.Errorf("%s names the work kind", path)
		}
		if !strings.Contains(body, `"book"`) || !strings.Contains(body, `"author"`) {
			t.Errorf("%s lacks books or authors", path)
		}
	}
	for path, want := range map[string]int{
		"/public/kinds/work":             http.StatusNotFound,
		"/public/items/work/hidden-work": http.StatusNotFound,
	} {
		if code, body := call(t, srv, "GET", path, "", ""); code != want {
			t.Errorf("%s: %d %s, want %d", path, code, body, want)
		}
	}
	for _, path := range []string{"/public/items?limit=100", "/public/items?kind=work&limit=100", "/admin/items", "/admin/entries?kind=work"} {
		if code, body := call(t, srv, "GET", path, token, ""); code != http.StatusOK || strings.TrimSpace(body) != "[]" {
			t.Errorf("%s: %d %s, want nothing", path, code, body)
		}
	}
	if code, body := call(t, srv, "PUT", "/admin/settings/kinds/work", token, `{"title":"works"}`); code != http.StatusNotFound {
		t.Errorf("settings of works: %d %s", code, body)
	}
	if slices.ContainsFunc(kind.Listed(), func(k kind.Kind) bool { return k.Name == kind.Work }) {
		t.Error("works are a listed kind")
	}
}
