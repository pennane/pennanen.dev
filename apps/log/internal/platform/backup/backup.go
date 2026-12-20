package backup

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

type R2 struct {
	AccountID       string
	AccessKeyID     string
	SecretAccessKey string
	Bucket          string
	Endpoint        string
	HTTP            *http.Client
}

type Backup struct {
	DB         *sql.DB
	ScratchDir string
	Target     R2
}

func (b *Backup) Run(ctx context.Context) (string, error) {
	snapshot := filepath.Join(b.ScratchDir, fmt.Sprintf("log-snapshot-%d.db", time.Now().UnixNano()))
	defer os.Remove(snapshot)
	if _, err := b.DB.ExecContext(ctx, `VACUUM INTO ?`, snapshot); err != nil {
		return "", fmt.Errorf("snapshot: %w", err)
	}
	compressed, err := gzipFile(snapshot)
	if err != nil {
		return "", err
	}
	key := "backups/log-" + time.Now().UTC().Format("2006-01-02T150405Z") + ".db.gz"
	return key, b.Target.Put(ctx, key, compressed, "application/gzip")
}

func gzipFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := io.Copy(zw, f); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (r R2) credentials() Credentials {
	return Credentials{
		AccessKeyID:     r.AccessKeyID,
		SecretAccessKey: r.SecretAccessKey,
		Region:          "auto",
		Service:         "s3",
	}
}

func (r R2) objectURL(key string) string {
	endpoint := r.Endpoint
	if endpoint == "" {
		endpoint = fmt.Sprintf("https://%s.r2.cloudflarestorage.com", r.AccountID)
	}
	return endpoint + "/" + r.Bucket + "/" + key
}

func (r R2) client() *http.Client {
	if r.HTTP != nil {
		return r.HTTP
	}
	return &http.Client{Timeout: 2 * time.Minute}
}

func (r R2) Put(ctx context.Context, key string, body []byte, contentType string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, r.objectURL(key), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", contentType)
	sum := sha256.Sum256(body)
	Sign(req, hex.EncodeToString(sum[:]), r.credentials(), time.Now())
	res, err := r.client().Do(req)
	if err != nil {
		return fmt.Errorf("upload: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		detail, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
		return fmt.Errorf("upload: status %d: %s", res.StatusCode, detail)
	}
	return nil
}

type Stored struct {
	Found bool
	Size  int64
}

func (r R2) Head(ctx context.Context, key string) (Stored, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, r.objectURL(key), nil)
	if err != nil {
		return Stored{}, err
	}
	Sign(req, sha256Hex(nil), r.credentials(), time.Now())
	res, err := r.client().Do(req)
	if err != nil {
		return Stored{}, fmt.Errorf("head: %w", err)
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return Stored{}, nil
	case res.StatusCode/100 != 2:
		return Stored{}, fmt.Errorf("head: status %d", res.StatusCode)
	}
	return Stored{Found: true, Size: res.ContentLength}, nil
}

func (r R2) PresignPut(key, contentType string, life time.Duration, now time.Time) (string, error) {
	req, err := http.NewRequest(http.MethodPut, r.objectURL(key), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", contentType)
	return Presign(req, r.credentials(), now, life), nil
}
