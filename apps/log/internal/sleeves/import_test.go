package sleeves_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/platform/db"
	"github.com/pennane/pennanen.dev/apps/log/internal/platform/images"
	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/sleeves"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/take"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

type shelf struct {
	t        *testing.T
	ctx      context.Context
	store    *store.Store
	pictures *images.Store
	photos   string
}

func newShelf(t *testing.T) *shelf {
	t.Helper()
	ctx := context.Background()
	d, err := db.Open(ctx, filepath.Join(t.TempDir(), "log.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if err := take.WriteKindStatuses(ctx, d, kind.All()); err != nil {
		t.Fatal(err)
	}
	return &shelf{t: t, ctx: ctx, store: store.Open(d), pictures: &images.Store{Dir: t.TempDir()}, photos: t.TempDir()}
}

func (s *shelf) own(releaseID int64, title string, artists ...string) int64 {
	s.t.Helper()
	credits := []reading.DiscogsCredit{}
	for i, name := range artists {
		credits = append(credits, reading.DiscogsCredit{ID: releaseID*10 + int64(i), Name: name})
	}
	release := record.Identity{Source: record.SourceDiscogsRelease, ExternalID: strconv.FormatInt(releaseID, 10)}
	if err := s.store.PutClaim(s.ctx, release, reading.DiscogsRelease{
		ID: releaseID, Title: title, Artists: credits,
		Formats: []reading.DiscogsFormat{{Name: "Vinyl", Descriptions: []string{"LP", "Album"}}},
	}); err != nil {
		s.t.Fatal(err)
	}
	copyOf := record.Identity{Source: record.SourceDiscogsTake, ExternalID: strconv.FormatInt(releaseID+1000, 10)}
	if err := s.store.PutClaimAbout(s.ctx, copyOf, release, reading.DiscogsTake{InstanceID: releaseID + 1000, ReleaseID: releaseID}); err != nil {
		s.t.Fatal(err)
	}
	itemID, err := s.store.FindByIdentity(s.ctx, release.Source, release.ExternalID)
	if err != nil {
		s.t.Fatal(err)
	}
	return itemID
}

func (s *shelf) photo(name string, shade uint8) {
	s.t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 40))
	for y := range 40 {
		for x := range 40 {
			img.Set(x, y, color.RGBA{R: shade, G: uint8(x), B: uint8(y), A: 255})
		}
	}
	var body bytes.Buffer
	if err := jpeg.Encode(&body, img, nil); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.photos, name), body.Bytes(), 0o644); err != nil {
		s.t.Fatal(err)
	}
}

func (s *shelf) importAll(mode sleeves.Mode) map[string]sleeves.Line {
	s.t.Helper()
	report, err := sleeves.Import(s.ctx, s.store, s.pictures, s.photos, mode)
	if err != nil {
		s.t.Fatal(err)
	}
	byFile := map[string]sleeves.Line{}
	for _, line := range report {
		byFile[line.File] = line
	}
	return byFile
}

func (s *shelf) sleeveOf(itemID int64) *store.Sleeve {
	s.t.Helper()
	sleeve, err := s.store.SleeveOf(s.ctx, itemID)
	if err != nil {
		s.t.Fatal(err)
	}
	return sleeve
}

func TestOldPhotosFindTheirOwnedAlbums(t *testing.T) {
	s := newShelf(t)
	gold := s.own(1, "Gold / Greatest Hits", "ABBA")
	rock := s.own(2, "Let There Be Rock", "AC/DC")
	finnhits := s.own(3, "80-luvun Finnhits", "Various")
	s.own(4, "Greatest Hits", "Queen")
	s.own(5, "Greatest Hits", "Eagles")
	s.photo("abba_gold: greatest hits_0.jpg", 10)
	s.photo("abba_gold: greatest hits_1.jpg", 20)
	s.photo("ac:dc_let there be rock_0.jpg", 30)
	s.photo("80-luvun finnhits_0.jpg", 40)
	s.photo("greatest hits_0.jpg", 50)
	s.photo("eurythmics_savage_0.jpg", 60)
	s.photo("queen_greatest hits_1.jpg", 70)
	if err := os.WriteFile(filepath.Join(s.photos, "notes.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}

	got := s.importAll(sleeves.Writing)
	for file, want := range map[string]sleeves.Outcome{
		"abba_gold: greatest hits_0.jpg": sleeves.Set,
		"abba_gold: greatest hits_1.jpg": sleeves.Set,
		"ac:dc_let there be rock_0.jpg":  sleeves.Set,
		"80-luvun finnhits_0.jpg":        sleeves.Set,
		"queen_greatest hits_1.jpg":      sleeves.Set,
		"greatest hits_0.jpg":            sleeves.SeveralAlbums,
		"eurythmics_savage_0.jpg":        sleeves.NoAlbum,
		"notes.txt":                      sleeves.NotASleeve,
	} {
		if got[file].Outcome != want {
			t.Errorf("%s: %+v, want %s", file, got[file], want)
		}
	}
	if line := got["abba_gold: greatest hits_0.jpg"]; line.ItemID != gold || line.Title != "gold/ greatest hits" || line.Artist != "abba" {
		t.Errorf("abba line = %+v", line)
	}
	if sleeve := s.sleeveOf(gold); sleeve == nil || sleeve.Front == nil || sleeve.Back == nil || sleeve.Front.Display == sleeve.Back.Display {
		t.Errorf("gold sleeve = %+v", sleeve)
	}
	if sleeve := s.sleeveOf(rock); sleeve == nil || sleeve.Front == nil || sleeve.Back != nil {
		t.Errorf("rock sleeve = %+v", sleeve)
	}
	if sleeve := s.sleeveOf(finnhits); sleeve == nil || sleeve.Front == nil {
		t.Errorf("finnhits sleeve = %+v", sleeve)
	}
	if _, err := s.pictures.Read(s.sleeveOf(rock).Front.Original); err != nil {
		t.Errorf("original not stored: %v", err)
	}

	again := s.importAll(sleeves.Writing)
	for file, line := range again {
		if line.Outcome == sleeves.Set {
			t.Errorf("%s set again", file)
		}
	}
	if again["abba_gold: greatest hits_0.jpg"].Outcome != sleeves.AlreadySet {
		t.Errorf("second run: %+v", again["abba_gold: greatest hits_0.jpg"])
	}

	var printed strings.Builder
	report, _ := sleeves.Import(s.ctx, s.store, s.pictures, s.photos, sleeves.Checking)
	report.Print(&printed)
	if !strings.Contains(printed.String(), "no owned album") || !strings.Contains(printed.String(), "eurythmics – savage") {
		t.Errorf("printed:\n%s", printed.String())
	}
}

func TestCheckingWritesNothing(t *testing.T) {
	s := newShelf(t)
	gold := s.own(1, "Gold / Greatest Hits", "ABBA")
	s.photo("abba_gold: greatest hits_0.jpg", 10)
	if line := s.importAll(sleeves.Checking)["abba_gold: greatest hits_0.jpg"]; line.Outcome != sleeves.WouldSet || line.ItemID != gold {
		t.Errorf("checking: %+v", line)
	}
	if sleeve := s.sleeveOf(gold); sleeve != nil {
		t.Errorf("checking wrote %+v", sleeve)
	}
	entries, _ := os.ReadDir(s.pictures.Dir)
	if len(entries) != 0 {
		t.Errorf("checking stored %d images", len(entries))
	}
}

func TestAPhotoApAlreadyChoseIsKept(t *testing.T) {
	s := newShelf(t)
	gold := s.own(1, "Gold / Greatest Hits", "ABBA")
	chosen := store.SleevePhoto{Original: "chosen.jpg", Display: "chosen-800.jpg"}
	if err := s.store.SetSleevePhoto(s.ctx, gold, store.SleeveFront, chosen); err != nil {
		t.Fatal(err)
	}
	s.photo("abba_gold: greatest hits_0.jpg", 10)
	if line := s.importAll(sleeves.Writing)["abba_gold: greatest hits_0.jpg"]; line.Outcome != sleeves.KeptAnother {
		t.Errorf("import over ap's photo: %+v", line)
	}
	if sleeve := s.sleeveOf(gold); *sleeve.Front != chosen {
		t.Errorf("front = %+v", sleeve.Front)
	}
}
