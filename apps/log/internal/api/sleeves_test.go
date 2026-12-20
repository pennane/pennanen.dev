package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/api"
	"github.com/pennane/pennanen.dev/apps/log/internal/platform/db"
	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/rule"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/discogs"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/take"
	"github.com/pennane/pennanen.dev/apps/log/internal/world"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

func newServerWithAnOwnedAlbum(t *testing.T, shown, originals map[string][]byte) (*httptest.Server, int64) {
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
	srv := httptest.NewServer((&api.Server{Store: st, AdminToken: token, Images: imagesBucket(t, shown, originals)}).Handler())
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
	shown, originals := map[string][]byte{}, map[string][]byte{}
	for _, name := range []string{"a", "c"} {
		originals[strings.Repeat(name, 64)+".jpg"] = []byte(name)
	}
	for _, name := range []string{"b", "d"} {
		shown[strings.Repeat(name, 64)+".jpg"] = []byte(name)
	}
	srv, albumID := newServerWithAnOwnedAlbum(t, shown, originals)
	path := "/admin/items/" + strconv.FormatInt(albumID, 10) + "/sleeve/"
	photo := func(original, display string) string {
		return `{"original":"` + strings.Repeat(original, 64) + `.jpg","display":"` + strings.Repeat(display, 64) + `.jpg"}`
	}
	if got := publicSleeve(t, srv); got != nil {
		t.Fatalf("sleeve before photos = %+v", got)
	}

	status, body := call(t, srv, "PUT", path+"front", token, photo("a", "b"))
	if status != http.StatusOK || !strings.Contains(body, `"original":"`+strings.Repeat("a", 64)+`.jpg"`) {
		t.Fatalf("set front: %d %s", status, body)
	}
	if got := publicSleeve(t, srv); got == nil || got.Front != strings.Repeat("b", 64)+".jpg" || got.Back != "" {
		t.Fatalf("public sleeve = %+v", got)
	}
	if status, _ := call(t, srv, "PUT", path+"front", "", photo("a", "b")); status != http.StatusUnauthorized {
		t.Errorf("anonymous set: %d", status)
	}
	if status, _ := call(t, srv, "PUT", path+"back", token, photo("a", "e")); status != http.StatusUnprocessableEntity {
		t.Errorf("a display size the bucket lacks: %d", status)
	}
	if status, _ := call(t, srv, "PUT", path+"back", token, photo("b", "d")); status != http.StatusUnprocessableEntity {
		t.Errorf("an original that is only in the public bucket: %d", status)
	}
	if status, _ := call(t, srv, "PUT", path+"back", token, `{"original":"../x","display":"../y"}`); status != http.StatusUnprocessableEntity {
		t.Errorf("a name that is no image: %d", status)
	}

	if status, body := call(t, srv, "PUT", path+"back", token, photo("c", "d")); status != http.StatusOK {
		t.Fatalf("set back: %d %s", status, body)
	}
	if got := publicSleeve(t, srv); got == nil || got.Back == "" {
		t.Fatalf("public sleeve with a back = %+v", got)
	}
	if status, body := call(t, srv, "GET", "/admin/albums/owned", token, ""); status != http.StatusOK ||
		!strings.Contains(body, `"title":"Disraeli Gears"`) || !strings.Contains(body, `"artists":["Cream"]`) || !strings.Contains(body, `"sleeve"`) {
		t.Errorf("owned albums: %d %s", status, body)
	}
	if status, _ := call(t, srv, "GET", "/admin/albums/owned", "", ""); status != http.StatusUnauthorized {
		t.Errorf("anonymous owned albums: %d", status)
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
	present := strings.Repeat("1", 64) + ".jpg"
	srv, albumID := newServerWithAnOwnedAlbum(t, map[string][]byte{present: []byte("x")}, map[string][]byte{present: []byte("x")})
	path := "/admin/items/" + strconv.FormatInt(albumID, 10) + "/sleeve/"
	missing := strings.Repeat("0", 64) + ".jpg"
	if status, _ := call(t, srv, "PUT", path+"front", token, `{"original":"`+missing+`","display":"`+present+`"}`); status != http.StatusUnprocessableEntity {
		t.Errorf("never uploaded: %d", status)
	}
	if status, _ := call(t, srv, "PUT", path+"spine", token, `{"original":"`+present+`","display":"`+present+`"}`); status != http.StatusUnprocessableEntity {
		t.Errorf("spine: %d", status)
	}
	if status, _ := call(t, srv, "DELETE", path+"front", "", ""); status != http.StatusUnauthorized {
		t.Errorf("no token: %d", status)
	}
}
