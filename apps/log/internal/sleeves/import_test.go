package sleeves_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/platform/images"
	"github.com/pennane/pennanen.dev/apps/log/internal/sleeves"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
)

type fakeLog struct {
	owned []store.OwnedAlbum
	sets  int
}

func (f *fakeLog) OwnedAlbums(context.Context) ([]store.OwnedAlbum, error) {
	return f.owned, nil
}

func (f *fakeLog) SetSleevePhoto(_ context.Context, itemID int64, side store.SleeveSide, photo store.SleevePhoto) error {
	f.sets++
	for i := range f.owned {
		if f.owned[i].ItemID != itemID {
			continue
		}
		if f.owned[i].Sleeve == nil {
			f.owned[i].Sleeve = &store.Sleeve{}
		}
		if side == store.SleeveFront {
			f.owned[i].Sleeve.Front = &photo
		} else {
			f.owned[i].Sleeve.Back = &photo
		}
	}
	return nil
}

type fakeBucket struct {
	objects map[string][]byte
	where   map[string]images.Destination
	puts    int
	heads   int
}

func (f *fakeBucket) Upload(_ context.Context, destination images.Destination, name string, body []byte) (images.Upload, error) {
	f.heads++
	if _, found := f.objects[name]; found {
		return images.AlreadyThere, nil
	}
	f.puts++
	f.objects[name] = body
	f.where[name] = destination
	return images.Uploaded, nil
}

type shelf struct {
	t      *testing.T
	ctx    context.Context
	log    *fakeLog
	bucket *fakeBucket
	photos string
}

func newShelf(t *testing.T) *shelf {
	t.Helper()
	return &shelf{t: t, ctx: context.Background(), log: &fakeLog{}, bucket: &fakeBucket{objects: map[string][]byte{}, where: map[string]images.Destination{}}, photos: t.TempDir()}
}

func (s *shelf) own(itemID int64, title string, artists ...string) int64 {
	s.log.owned = append(s.log.owned, store.OwnedAlbum{ItemID: itemID, Releases: []store.OwnedRelease{{Title: title, Artists: artists}}})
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
	report, err := sleeves.Import(s.ctx, s.log, s.bucket, s.photos, mode)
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
	for _, album := range s.log.owned {
		if album.ItemID == itemID {
			return album.Sleeve
		}
	}
	return nil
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
	if _, stored := s.bucket.objects[s.sleeveOf(rock).Front.Original]; !stored {
		t.Error("original not uploaded")
	}
	if _, stored := s.bucket.objects[s.sleeveOf(rock).Front.Display]; !stored {
		t.Error("display size not uploaded")
	}
	if s.bucket.where[s.sleeveOf(rock).Front.Original] != images.Original || s.bucket.where[s.sleeveOf(rock).Front.Display] != images.Shown {
		t.Errorf("destinations %v", s.bucket.where)
	}
	putsAfterFirstRun, setsAfterFirstRun := s.bucket.puts, s.log.sets

	again := s.importAll(sleeves.Writing)
	for file, line := range again {
		if line.Outcome == sleeves.Set {
			t.Errorf("%s set again", file)
		}
	}
	if again["abba_gold: greatest hits_0.jpg"].Outcome != sleeves.AlreadySet {
		t.Errorf("second run: %+v", again["abba_gold: greatest hits_0.jpg"])
	}

	if s.bucket.puts != putsAfterFirstRun || s.log.sets != setsAfterFirstRun {
		t.Errorf("second run wrote: %d puts, %d sets", s.bucket.puts-putsAfterFirstRun, s.log.sets-setsAfterFirstRun)
	}

	var printed strings.Builder
	report, _ := sleeves.Import(s.ctx, s.log, s.bucket, s.photos, sleeves.Checking)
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
	if s.bucket.heads != 0 || s.bucket.puts != 0 || s.log.sets != 0 {
		t.Errorf("checking touched the bucket or the log: %d heads, %d puts, %d sets", s.bucket.heads, s.bucket.puts, s.log.sets)
	}
}

func TestAPhotoApAlreadyChoseIsKept(t *testing.T) {
	s := newShelf(t)
	gold := s.own(1, "Gold / Greatest Hits", "ABBA")
	chosen := store.SleevePhoto{Original: "chosen.jpg", Display: "chosen-800.jpg"}
	s.log.owned[0].Sleeve = &store.Sleeve{Front: &chosen}
	s.photo("abba_gold: greatest hits_0.jpg", 10)
	if line := s.importAll(sleeves.Writing)["abba_gold: greatest hits_0.jpg"]; line.Outcome != sleeves.KeptAnother {
		t.Errorf("import over ap's photo: %+v", line)
	}
	if sleeve := s.sleeveOf(gold); *sleeve.Front != chosen {
		t.Errorf("front = %+v", sleeve.Front)
	}
	if s.bucket.puts != 0 {
		t.Errorf("uploaded %d images over a kept photo", s.bucket.puts)
	}
}

func TestAnImageAlreadyInTheBucketIsNotUploadedAgain(t *testing.T) {
	s := newShelf(t)
	s.own(1, "Gold / Greatest Hits", "ABBA")
	s.photo("abba_gold: greatest hits_0.jpg", 10)
	s.importAll(sleeves.Writing)
	s.log.owned[0].Sleeve = nil
	putsBefore := s.bucket.puts
	s.importAll(sleeves.Writing)
	if s.bucket.puts != putsBefore || s.log.owned[0].Sleeve == nil {
		t.Errorf("puts %d then %d, sleeve %+v", putsBefore, s.bucket.puts, s.log.owned[0].Sleeve)
	}
}

func TestTheAPIClientListsOwnedAlbumsAndSetsPhotosWithTheAdminToken(t *testing.T) {
	var setPath, setBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodGet {
			w.Write([]byte(`[{"itemId":7,"releases":[{"title":"Gold","artists":["ABBA"]}],"sleeve":{"front":{"original":"o.jpg","display":"d.jpg"}}}]`))
			return
		}
		body, _ := io.ReadAll(r.Body)
		setPath, setBody = r.URL.Path, string(body)
	}))
	defer srv.Close()
	client := sleeves.API{BaseURL: srv.URL + "/", Token: "secret"}

	owned, err := client.OwnedAlbums(t.Context())
	if err != nil || len(owned) != 1 || owned[0].ItemID != 7 || owned[0].Releases[0].Artists[0] != "ABBA" || owned[0].Sleeve.Front.Display != "d.jpg" {
		t.Fatalf("owned = %+v, %v", owned, err)
	}
	if err := client.SetSleevePhoto(t.Context(), 7, store.SleeveBack, store.SleevePhoto{Original: "o.jpg", Display: "d.jpg"}); err != nil {
		t.Fatal(err)
	}
	if setPath != "/admin/items/7/sleeve/back" || setBody != `{"original":"o.jpg","display":"d.jpg"}` {
		t.Errorf("set %s %s", setPath, setBody)
	}
	if _, err := (sleeves.API{BaseURL: srv.URL, Token: "wrong"}).OwnedAlbums(t.Context()); err == nil {
		t.Error("a wrong token listed albums")
	}
}
