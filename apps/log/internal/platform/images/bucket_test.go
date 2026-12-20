package images_test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/platform/backup"
	"github.com/pennane/pennanen.dev/apps/log/internal/platform/images"
)

type fakeS3 struct {
	mu      sync.Mutex
	objects map[string][]byte
	puts    int
	heads   int
}

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := strings.TrimPrefix(r.URL.Path, "/images-bucket/")
	switch r.Method {
	case http.MethodPut:
		body, _ := io.ReadAll(r.Body)
		f.objects[key] = body
		f.puts++
	case http.MethodHead:
		f.heads++
		body, found := f.objects[key]
		if !found {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	}
}

func pngBytes(t *testing.T, shade uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: shade, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func newBucket(t *testing.T) (*images.Bucket, *fakeS3) {
	t.Helper()
	fake := &fakeS3{objects: map[string][]byte{}}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	return &images.Bucket{
		R2:        backup.R2{AccessKeyID: "id", SecretAccessKey: "secret", Bucket: "images-bucket", Endpoint: srv.URL},
		PublicURL: "https://pub-x.r2.dev",
	}, fake
}

func TestMovingSkipsWhatTheBucketAlreadyHasAndVerifiesEverything(t *testing.T) {
	bucket, fake := newBucket(t)
	dir := t.TempDir()
	first, second := pngBytes(t, 1), pngBytes(t, 2)
	firstName, secondName := images.NameOf(first), images.NameOf(second)
	os.WriteFile(filepath.Join(dir, firstName), first, 0o644)
	os.WriteFile(filepath.Join(dir, secondName), second, 0o644)
	os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o644)
	fake.objects[firstName] = first

	moved, err := bucket.Move(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if moved.Uploaded != 1 || moved.AlreadyThere != 1 || moved.Verified != 2 || len(moved.Skipped) != 1 || len(moved.Failed) != 0 {
		t.Errorf("moved = %+v", moved)
	}
	if fake.puts != 1 || string(fake.objects[secondName]) != string(second) {
		t.Errorf("puts %d, stored %d bytes", fake.puts, len(fake.objects[secondName]))
	}
	if _, err := os.Stat(filepath.Join(dir, firstName)); err != nil {
		t.Errorf("moving deleted a file: %v", err)
	}
}

func TestMovingReportsAnObjectWhoseSizeDiffers(t *testing.T) {
	bucket, fake := newBucket(t)
	dir := t.TempDir()
	body := pngBytes(t, 1)
	name := images.NameOf(body)
	os.WriteFile(filepath.Join(dir, name), body, 0o644)
	fake.objects[name] = body[:len(body)-1]

	moved, err := bucket.Move(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if moved.Verified != 0 || len(moved.Failed) != 1 {
		t.Errorf("moved = %+v", moved)
	}
}

func TestMovingRefusesAFileThatIsNotNamedByItsContent(t *testing.T) {
	bucket, fake := newBucket(t)
	dir := t.TempDir()
	name := images.NameOf(pngBytes(t, 1))
	os.WriteFile(filepath.Join(dir, name), pngBytes(t, 2), 0o644)

	moved, _ := bucket.Move(t.Context(), dir)
	if len(moved.Failed) != 1 || fake.puts != 0 {
		t.Errorf("moved = %+v, puts %d", moved, fake.puts)
	}
}

func TestPresigningNamesOnlyContentAddressedImages(t *testing.T) {
	bucket, _ := newBucket(t)
	name := images.NameOf(pngBytes(t, 1))
	presigned, err := bucket.Presign([]string{name}, time.Now())
	if err != nil || len(presigned) != 1 || presigned[0].ContentType != "image/png" {
		t.Fatalf("presigned %+v, %v", presigned, err)
	}
	for _, part := range []string{"/images-bucket/" + name, "X-Amz-Signature=", "X-Amz-Expires=600", "content-type%3Bhost"} {
		if !strings.Contains(presigned[0].URL, part) {
			t.Errorf("%s missing from %s", part, presigned[0].URL)
		}
	}
	if _, err := bucket.Presign([]string{"../backups/log.db.gz"}, time.Now()); err == nil {
		t.Error("presigned a name that is not an image")
	}
}

func TestOldLinksRedirectToThePublicBucket(t *testing.T) {
	bucket, _ := newBucket(t)
	name := images.NameOf(pngBytes(t, 1))
	req := httptest.NewRequest("GET", "/images/"+name, nil)
	req.SetPathValue("name", name)
	res := httptest.NewRecorder()
	bucket.Redirect(res, req)
	if res.Code != http.StatusMovedPermanently || res.Header().Get("Location") != "https://pub-x.r2.dev/"+name {
		t.Errorf("%d %s", res.Code, res.Header().Get("Location"))
	}
}
