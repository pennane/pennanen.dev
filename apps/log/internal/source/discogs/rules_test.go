package discogs_test

import (
	"context"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/discogs"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

func (h *harness) view(t *testing.T, id record.Identity) store.ItemView {
	t.Helper()
	view, err := h.store.GetItem(context.Background(), h.itemOf(t, id))
	if err != nil {
		t.Fatal(err)
	}
	return view
}

func wildFrontierArtist() record.Identity {
	return record.Identity{Source: record.SourceDiscogsArtist, ExternalID: "3"}
}

func TestAnOwnedAlbumAndItsArtistAreLogged(t *testing.T) {
	h := newHarness(t, wildFrontierCopy(100))
	h.run(t)
	for _, id := range []record.Identity{releaseIdentity(21), wildFrontierArtist()} {
		entry := h.view(t, id).Entry
		if entry == nil || entry.Status != kind.Untriaged {
			t.Errorf("%s entry = %+v", id, entry)
		}
	}
}

func TestCopiesCountEachCopy(t *testing.T) {
	h := newHarness(t, wildFrontierCopy(100), wildFrontierCopy(101))
	h.run(t)
	for _, id := range []record.Identity{releaseIdentity(21), wildFrontierArtist()} {
		if got := h.view(t, id).Verdicts.Values[kind.FieldCopies]; got != int64(2) {
			t.Errorf("%s copies = %v, want 2", id, got)
		}
	}
}

func TestAGoneCopyLeavesTheEntryButNoCopies(t *testing.T) {
	h := newHarness(t, wildFrontierCopy(100))
	h.run(t)
	other := wildFrontierCopy(200)
	other.Release = reading.DiscogsRelease{ID: 22, Title: "Other Album", Year: 2014, Formats: other.Release.Formats}
	h.collection.copies = []discogs.Copy{other}
	h.run(t)
	for _, id := range []record.Identity{releaseIdentity(21), wildFrontierArtist()} {
		view := h.view(t, id)
		if view.Entry == nil {
			t.Errorf("%s lost its entry", id)
		}
		if got, counted := view.Verdicts.Values[kind.FieldCopies]; counted {
			t.Errorf("%s copies = %v, want none", id, got)
		}
	}
}

func TestADismissedAlbumIsNotLoggedAgain(t *testing.T) {
	h := newHarness(t, wildFrontierCopy(100))
	h.run(t)
	albumID := h.itemOf(t, releaseIdentity(21))
	dismissed := store.Dismissed
	if err := h.store.ChangeEntry(context.Background(), albumID, store.EntryChange{Dismissal: &dismissed}); err != nil {
		t.Fatal(err)
	}
	h.collection.copies = append(h.collection.copies, wildFrontierCopy(101))
	h.run(t)
	if view := h.view(t, releaseIdentity(21)); view.DismissedAt == "" {
		t.Errorf("album came back: %+v", view.Entry)
	}
}
