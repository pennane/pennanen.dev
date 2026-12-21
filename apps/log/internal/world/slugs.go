package world

import (
	"context"
	"fmt"
	"slices"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

type SlugStanding string

const (
	SlugAwaitingTitles SlugStanding = "awaiting-titles"
	SlugProvisional    SlugStanding = "provisional"
	SlugFixed          SlugStanding = "fixed"
)

const noItem int64 = 0

const (
	listingPages = "page"
	readingList  = "to-read"
)

func reservedSlugs(kindName string) []string {
	if kindName == kind.Work {
		return []string{listingPages, readingList}
	}
	return []string{listingPages}
}

func standingOfANewSlug(kindName string) SlugStanding {
	if kindName == kind.Work {
		return SlugAwaitingTitles
	}
	return SlugProvisional
}

func FreeSlug(ctx context.Context, q record.Queryer, kindName, base string) (string, error) {
	return SlugFreeFor(ctx, q, noItem, kindName, base)
}

func SlugFreeFor(ctx context.Context, q record.Queryer, itemID int64, kindName, base string) (string, error) {
	for attempt := 1; ; attempt++ {
		slug := base
		if attempt > 1 {
			slug = fmt.Sprintf("%s-%d", base, attempt)
		}
		if slices.Contains(reservedSlugs(kindName), slug) {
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
	return FoldAddress(s.ctx, s.q, target, folded)
}

func FoldAddress(ctx context.Context, q record.Queryer, target, folded int64) error {
	var slug string
	var standing SlugStanding
	if err := q.QueryRowContext(ctx,
		`DELETE FROM item WHERE id = ? RETURNING slug, slug_standing`, folded).Scan(&slug, &standing); err != nil {
		return err
	}
	if standing == SlugFixed {
		_, err := q.ExecContext(ctx, `UPDATE item SET slug = ?, slug_standing = ? WHERE id = ? AND slug_standing <> ?`, slug, SlugFixed, target, SlugFixed)
		return err
	}
	_, err := q.ExecContext(ctx, `UPDATE item SET slug = ?1 WHERE id = ?2 AND slug_standing <> ?3 AND length(slug) > length(?1)`, slug, target, SlugFixed)
	return err
}
