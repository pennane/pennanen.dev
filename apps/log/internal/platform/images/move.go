package images

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type Moved struct {
	Uploaded     int
	AlreadyThere int
	Verified     int
	Skipped      []string
	Failed       []string
}

func (b *Bucket) Move(ctx context.Context, dir string) (Moved, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return Moved{}, err
	}
	var moved Moved
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !IsName(name) {
			moved.Skipped = append(moved.Skipped, name)
			continue
		}
		body, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return moved, err
		}
		if NameOf(body) != name {
			moved.Failed = append(moved.Failed, name+": content does not match its name")
			continue
		}
		upload, err := b.Upload(ctx, name, body)
		if err != nil {
			return moved, fmt.Errorf("%s: %w", name, err)
		}
		if upload == Uploaded {
			moved.Uploaded++
		} else {
			moved.AlreadyThere++
		}
		stored, err := b.R2.Head(ctx, name)
		if err != nil {
			return moved, fmt.Errorf("%s: %w", name, err)
		}
		if !stored.Found || stored.Size != int64(len(body)) {
			moved.Failed = append(moved.Failed, fmt.Sprintf("%s: bucket has %d bytes, expected %d", name, stored.Size, len(body)))
			continue
		}
		moved.Verified++
	}
	return moved, nil
}

func (m Moved) Print(w io.Writer) {
	for _, name := range m.Skipped {
		fmt.Fprintf(w, "skipped %s\n", name)
	}
	for _, failure := range m.Failed {
		fmt.Fprintf(w, "FAILED %s\n", failure)
	}
	fmt.Fprintf(w, "%d uploaded, %d already there, %d verified by size, %d skipped, %d failed\n",
		m.Uploaded, m.AlreadyThere, m.Verified, len(m.Skipped), len(m.Failed))
}
