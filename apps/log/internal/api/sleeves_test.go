package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	_ "image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/api"
	"github.com/pennane/pennanen.dev/apps/log/internal/platform/db"
	"github.com/pennane/pennanen.dev/apps/log/internal/platform/images"
	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/rule"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/discogs"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/take"
	"github.com/pennane/pennanen.dev/apps/log/internal/world"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

func newServerWithAnOwnedAlbum(t *testing.T) (*httptest.Server, int64) {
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
	records := record.New(d, reading.ReadRecord, reading.ReadersVersion)
	st := store.New(d, records, world.New(d, records), []rule.Proposer{discogs.Proposer})
	srv := httptest.NewServer((&api.Server{Store: st, AdminToken: token, Images: &images.Store{Dir: t.TempDir()}}).Handler())
	t.Cleanup(srv.Close)
	release := record.Identity{Source: record.SourceDiscogsRelease, ExternalID: "21"}
	if err := st.PutClaim(ctx, release, reading.DiscogsRelease{
		ID: 21, Title: "Disraeli Gears", Artists: []reading.DiscogsCredit{{ID: 1, Name: "Cream"}},
		Formats: []reading.DiscogsFormat{{Name: "Vinyl", Descriptions: []string{"LP", "Album"}}},
	}); err != nil {
		t.Fatal(err)
	}
	copyOf := record.Identity{Source: record.SourceDiscogsTake, ExternalID: "100"}
	if err := st.PutClaimAbout(ctx, copyOf, release, reading.DiscogsTake{InstanceID: 100, ReleaseID: 21}); err != nil {
		t.Fatal(err)
	}
	if err := st.ProposeAll(ctx); err != nil {
		t.Fatal(err)
	}
	albumID, err := st.FindByIdentity(ctx, release.Source, release.ExternalID)
	if err != nil {
		t.Fatal(err)
	}
	return srv, albumID
}

func uploadedPhoto(t *testing.T, srv *httptest.Server, width, height int) string {
	t.Helper()
	var photo bytes.Buffer
	if err := png.Encode(&photo, image.NewRGBA(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	_, body := call(t, srv, "POST", "/admin/images/ticket", token, "")
	var ticket api.UploadTicket
	json.Unmarshal([]byte(body), &ticket)
	status, body := uploadImage(t, srv, ticket.Ticket, photo.Bytes())
	if status != http.StatusCreated {
		t.Fatalf("upload: %d %s", status, body)
	}
	var uploaded api.UploadedImage
	json.Unmarshal([]byte(body), &uploaded)
	return uploaded.Name
}

func publicSleeve(t *testing.T, srv *httptest.Server) *api.PublicSleeve {
	t.Helper()
	status, body := call(t, srv, "GET", "/public/items/album/disraeli-gears", "", "")
	if status != http.StatusOK {
		t.Fatalf("item: %d %s", status, body)
	}
	var item api.PublicItem
	if err := json.Unmarshal([]byte(body), &item); err != nil {
		t.Fatal(err)
	}
	return item.Sleeve
}

func TestAdminSetsAndRemovesSleevePhotosAndThePublicAlbumShowsTheirDisplaySize(t *testing.T) {
	srv, albumID := newServerWithAnOwnedAlbum(t)
	path := "/admin/items/" + strconv.FormatInt(albumID, 10) + "/sleeve/"
	if got := publicSleeve(t, srv); got != nil {
		t.Fatalf("sleeve before photos = %+v", got)
	}

	front := uploadedPhoto(t, srv, 1600, 1600)
	status, body := call(t, srv, "PUT", path+"front", token, `{"image":"`+front+`"}`)
	if status != http.StatusOK || !strings.Contains(body, `"original":"`+front+`"`) {
		t.Fatalf("set front: %d %s", status, body)
	}
	got := publicSleeve(t, srv)
	if got == nil || got.Front == "" || got.Front == front || got.Back != "" {
		t.Fatalf("public sleeve = %+v", got)
	}
	res, err := http.Get(srv.URL + "/images/" + got.Front)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if size, _, err := image.DecodeConfig(res.Body); res.StatusCode != http.StatusOK || err != nil || size.Width != 800 {
		t.Errorf("display size: %d %+v, %v", res.StatusCode, size, err)
	}

	back := uploadedPhoto(t, srv, 400, 400)
	if status, body := call(t, srv, "PUT", path+"back", token, `{"image":"`+back+`"}`); status != http.StatusOK {
		t.Fatalf("set back: %d %s", status, body)
	}
	if got := publicSleeve(t, srv); got == nil || got.Back == "" {
		t.Fatalf("public sleeve with a back = %+v", got)
	}
	if status, body := call(t, srv, "GET", "/public/items?kind=album&limit=10", "", ""); status != http.StatusOK || strings.Contains(body, "sleeve") {
		t.Errorf("list carries the sleeve: %s", body)
	}

	if status, body := call(t, srv, "DELETE", path+"front", token, ""); status != http.StatusOK {
		t.Fatalf("remove front: %d %s", status, body)
	}
	if got := publicSleeve(t, srv); got == nil || got.Front != "" || got.Back == "" {
		t.Errorf("public sleeve after removing the front = %+v", got)
	}
}

func TestASleevePhotoMustBeUploadedFirstAndOnASide(t *testing.T) {
	srv, albumID := newServerWithAnOwnedAlbum(t)
	path := "/admin/items/" + strconv.FormatInt(albumID, 10) + "/sleeve/"
	missing := strings.Repeat("0", 64) + ".jpg"
	if status, _ := call(t, srv, "PUT", path+"front", token, `{"image":"`+missing+`"}`); status != http.StatusUnprocessableEntity {
		t.Errorf("never uploaded: %d", status)
	}
	if status, _ := call(t, srv, "PUT", path+"spine", token, `{"image":"`+uploadedPhoto(t, srv, 10, 10)+`"}`); status != http.StatusUnprocessableEntity {
		t.Errorf("spine: %d", status)
	}
	if status, _ := call(t, srv, "DELETE", path+"front", "", ""); status != http.StatusUnauthorized {
		t.Errorf("no token: %d", status)
	}
}
