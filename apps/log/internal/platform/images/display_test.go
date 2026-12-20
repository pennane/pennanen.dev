package images_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"testing"

	"github.com/pennane/pennanen.dev/apps/log/internal/platform/images"
)

var (
	red  = color.RGBA{R: 255, A: 255}
	blue = color.RGBA{B: 255, A: 255}
)

func redLeftBlueRight(width, height int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			if x < width/2 {
				img.Set(x, y, red)
			} else {
				img.Set(x, y, blue)
			}
		}
	}
	return img
}

func encodedPNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func encodedJPEG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func withOrientation(t *testing.T, jpegBody []byte, orientation uint16) []byte {
	t.Helper()
	tiff := []byte{'M', 'M', 0, 42, 0, 0, 0, 8, 0, 1}
	entry := make([]byte, 12)
	binary.BigEndian.PutUint16(entry[0:], 0x0112)
	binary.BigEndian.PutUint16(entry[2:], 3)
	binary.BigEndian.PutUint32(entry[4:], 1)
	binary.BigEndian.PutUint16(entry[8:], orientation)
	tiff = append(append(tiff, entry...), 0, 0, 0, 0)
	payload := append([]byte("Exif\x00\x00"), tiff...)
	segment := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(segment[2:], uint16(len(payload)+2))
	segment = append(segment, payload...)
	return append(append(append([]byte{}, jpegBody[:2]...), segment...), jpegBody[2:]...)
}

func decoded(t *testing.T, body []byte) image.Image {
	t.Helper()
	if contentType := http.DetectContentType(body); contentType != "image/jpeg" {
		t.Fatalf("display size is %s, want image/jpeg", contentType)
	}
	img, err := jpeg.Decode(bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func isReddish(c color.Color) bool {
	r, _, b, _ := c.RGBA()
	return r > 0xC000 && b < 0x4000
}

func isBluish(c color.Color) bool {
	r, _, b, _ := c.RGBA()
	return b > 0xC000 && r < 0x4000
}

func TestTheDisplaySizeHasItsLongestSideAt800(t *testing.T) {
	body, err := images.DisplaySize(encodedPNG(t, redLeftBlueRight(2000, 1000)))
	if err != nil {
		t.Fatal(err)
	}
	got := decoded(t, body).Bounds()
	if got.Dx() != 800 || got.Dy() != 400 {
		t.Errorf("display size is %dx%d, want 800x400", got.Dx(), got.Dy())
	}
}

func TestASmallImageIsNotEnlarged(t *testing.T) {
	body, err := images.DisplaySize(encodedPNG(t, redLeftBlueRight(300, 500)))
	if err != nil {
		t.Fatal(err)
	}
	got := decoded(t, body).Bounds()
	if got.Dx() != 300 || got.Dy() != 500 {
		t.Errorf("display size is %dx%d, want 300x500", got.Dx(), got.Dy())
	}
}

func TestTheDisplaySizeIsTurnedTheWayTheCameraSays(t *testing.T) {
	rotatedClockwise := withOrientation(t, encodedJPEG(t, redLeftBlueRight(1600, 1000)), 6)
	body, err := images.DisplaySize(rotatedClockwise)
	if err != nil {
		t.Fatal(err)
	}
	img := decoded(t, body)
	got := img.Bounds()
	if got.Dx() != 500 || got.Dy() != 800 {
		t.Fatalf("display size is %dx%d, want 500x800", got.Dx(), got.Dy())
	}
	if top, bottom := img.At(250, 100), img.At(250, 700); !isReddish(top) || !isBluish(bottom) {
		t.Errorf("top %v and bottom %v, want red over blue", top, bottom)
	}
}

func TestTheDisplaySizeKeepsLeftAndRight(t *testing.T) {
	body, err := images.DisplaySize(encodedJPEG(t, redLeftBlueRight(1600, 1000)))
	if err != nil {
		t.Fatal(err)
	}
	img := decoded(t, body)
	if left, right := img.At(100, 250), img.At(700, 250); !isReddish(left) || !isBluish(right) {
		t.Errorf("left %v and right %v, want red then blue", left, right)
	}
}

func TestSavingWithADisplaySizeKeepsBoth(t *testing.T) {
	s := &images.Store{Dir: t.TempDir()}
	original := encodedPNG(t, redLeftBlueRight(1200, 1200))
	saved, err := s.SaveWithDisplaySize(context.Background(), original)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := s.Read(saved.Original)
	if err != nil || !bytes.Equal(stored, original) {
		t.Fatalf("original read back: %v", err)
	}
	display, err := s.Read(saved.Display)
	if err != nil {
		t.Fatal(err)
	}
	if got := decoded(t, display).Bounds(); got.Dx() != 800 {
		t.Errorf("display width %d", got.Dx())
	}
	again, err := s.SaveWithDisplaySize(context.Background(), original)
	if err != nil || again != saved {
		t.Errorf("saving again gave %+v, %v; want %+v", again, err, saved)
	}
}

func TestReadingAnUnknownImageIsNotFound(t *testing.T) {
	s := &images.Store{Dir: t.TempDir()}
	for _, name := range []string{"../log.db", "0000000000000000000000000000000000000000000000000000000000000000.jpg"} {
		if _, err := s.Read(name); !errors.Is(err, images.ErrNotFound) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestSomethingElseHasNoDisplaySize(t *testing.T) {
	if _, err := images.DisplaySize([]byte("not an image")); !errors.Is(err, images.ErrNotAnImage) {
		t.Errorf("got %v", err)
	}
}

func TestTransparencyShowsWhiteInTheDisplaySize(t *testing.T) {
	clear := image.NewNRGBA(image.Rect(0, 0, 40, 40))
	display, err := images.DisplaySize(encodedPNG(t, clear))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := decoded(t, display).At(20, 20).RGBA()
	if r>>8 < 250 || g>>8 < 250 || b>>8 < 250 {
		t.Fatalf("transparent pixel came out %d %d %d, want white", r>>8, g>>8, b>>8)
	}
}
