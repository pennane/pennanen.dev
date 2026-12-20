package images

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/platform/backup"
)

const (
	MaxBytes     = 10 << 20
	uploadWindow = 10 * time.Minute
)

var ErrNotAnImage = errors.New("not a jpg, png, webp or gif")

var extensionOf = map[string]string{
	"image/jpeg": "jpg",
	"image/png":  "png",
	"image/webp": "webp",
	"image/gif":  "gif",
}

var namePattern = regexp.MustCompile(`^[0-9a-f]{64}\.(jpg|png|webp|gif)$`)

func IsName(name string) bool {
	return namePattern.MatchString(name)
}

func ContentTypeOf(name string) string {
	for contentType, extension := range extensionOf {
		if strings.HasSuffix(name, "."+extension) {
			return contentType
		}
	}
	return ""
}

func NameOf(body []byte) string {
	extension, known := extensionOf[http.DetectContentType(body)]
	if !known {
		return ""
	}
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:]) + "." + extension
}

type Bucket struct {
	R2        backup.R2
	PublicURL string
}

type Presigned struct {
	Name        string `json:"name"`
	URL         string `json:"url"`
	ContentType string `json:"contentType"`
}

func (b *Bucket) Presign(names []string, now time.Time) ([]Presigned, error) {
	presigned := make([]Presigned, 0, len(names))
	for _, name := range names {
		if !IsName(name) {
			return nil, fmt.Errorf("%q is not a content-addressed image name", name)
		}
		contentType := ContentTypeOf(name)
		url, err := b.R2.PresignPut(name, contentType, uploadWindow, now)
		if err != nil {
			return nil, err
		}
		presigned = append(presigned, Presigned{Name: name, URL: url, ContentType: contentType})
	}
	return presigned, nil
}

func (b *Bucket) Has(ctx context.Context, name string) (bool, error) {
	stored, err := b.R2.Head(ctx, name)
	return stored.Found, err
}

type Upload string

const (
	Uploaded     Upload = "uploaded"
	AlreadyThere Upload = "already there"
)

func (b *Bucket) Upload(ctx context.Context, name string, body []byte) (Upload, error) {
	stored, err := b.R2.Head(ctx, name)
	if err != nil {
		return "", err
	}
	if stored.Found {
		return AlreadyThere, nil
	}
	return Uploaded, b.R2.Put(ctx, name, body, ContentTypeOf(name))
}

func (b *Bucket) Redirect(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if b == nil || b.PublicURL == "" || !IsName(name) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.Redirect(w, r, strings.TrimRight(b.PublicURL, "/")+"/"+name, http.StatusMovedPermanently)
}
