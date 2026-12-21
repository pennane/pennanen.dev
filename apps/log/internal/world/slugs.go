package world

import (
	"context"
	"fmt"
	"slices"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
)

type SlugStanding string

const (
	SlugProvisional SlugStanding = "provisional"
	SlugFixed       SlugStanding = "fixed"
)

const noItem int64 = 0

var reservedSlugs = []string{"page", "to-read"}

func FreeSlug(ctx context.Context, q record.Queryer, kindName, base string) (string, error) {
	return SlugFreeFor(ctx, q, noItem, kindName, base)
}

func SlugFreeFor(ctx context.Context, q record.Queryer, itemID int64, kindName, base string) (string, error) {
	for attempt := 1; ; attempt++ {
		slug := base
		if attempt > 1 {
			slug = fmt.Sprintf("%s-%d", base, attempt)
		}
		if slices.Contains(reservedSlugs, slug) {
			continue
		}
		var taken int
		if err := q.QueryRowContext(ctx, `SELECT count(*) FROM item WHERE kind = ? AND slug = ? AND id <> ?`, kindName, slug, itemID).Scan(&taken); err != nil {
			return "", err
		}
		if taken == 0 {
			return slug, nil
		}
	}
}

func (s *settling) foldAddress(target, folded int64) error {
	var slug string
	var standing SlugStanding
	if err := s.q.QueryRowContext(s.ctx,
		`DELETE FROM item WHERE id = ? RETURNING slug, slug_standing`, folded).Scan(&slug, &standing); err != nil {
		return err
	}
	_, err := s.q.ExecContext(s.ctx, `
		UPDATE item SET slug = ?1, slug_standing = ?2
		WHERE id = ?3 AND slug_standing = ?4 AND (?2 = ?5 OR length(slug) > length(?1))`,
		slug, standing, target, SlugProvisional, SlugFixed)
	return err
}
