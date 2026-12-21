package store

import (
	"context"
	"database/sql"

	"github.com/pennane/pennanen.dev/apps/log/internal/world"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/verdict"
)

func (s *Store) FixPublishedWorkSlugs(ctx context.Context) error {
	shown, err := s.publicOrder(ctx, kind.Book, EveryShown)
	if err != nil {
		return err
	}
	toFix := []int64{}
	if err := forChunks(shown, func(chunk []int64) error {
		works, err := s.itemIDs(ctx, `
			SELECT DISTINCT w.id FROM relation r JOIN item w ON w.id = r.to_id
			WHERE r.type = ? AND w.slug_standing = ? AND r.from_id IN (`+placeholders(len(chunk))+`)`,
			append([]any{kind.LinkVersionOf, world.SlugProvisional}, int64sAsArgs(chunk)...)...)
		toFix = append(toFix, works...)
		return err
	}); err != nil || len(toFix) == 0 {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		for _, workID := range toFix {
			if _, err := tx.ExecContext(ctx, `UPDATE item SET slug_standing = ? WHERE id = ?`, world.SlugFixed, workID); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) fixWorkSlugsBeforeHiding(ctx context.Context, itemIDs []int64) error {
	withBooks, err := s.holdsKind(ctx, itemIDs, kind.Book)
	if err != nil || !withBooks {
		return err
	}
	return s.FixPublishedWorkSlugs(ctx)
}

func (s *Store) RetitleWorkSlug(ctx context.Context, workID int64) error {
	if err := s.FixPublishedWorkSlugs(ctx); err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := s.retitleWorkSlug(ctx, tx, workID)
		return err
	})
}

func (s *Store) RetitleWorkSlugs(ctx context.Context) error {
	if err := s.FixPublishedWorkSlugs(ctx); err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		return s.retitleWorkSlugs(ctx, tx)
	})
}

func (w *BookWriter) TitlesLookedUp(ctx context.Context, workIDs []int64) error {
	if err := w.store.retitleWorkSlugs(ctx, w.tx); err != nil {
		return err
	}
	for _, workID := range workIDs {
		if _, err := w.tx.ExecContext(ctx, `UPDATE item SET slug_standing = ? WHERE id = ? AND slug_standing = ?`, world.SlugProvisional, workID, world.SlugAwaitingTitles); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) WorksAwaitingTitles(ctx context.Context) ([]int64, error) {
	return s.itemIDs(ctx, `SELECT id FROM item WHERE kind = ? AND slug_standing = ? ORDER BY id`, kind.Work, world.SlugAwaitingTitles)
}

func (s *Store) retitleWorkSlugs(ctx context.Context, tx *sql.Tx) error {
	works, err := s.itemIDsWith(ctx, tx, `SELECT id FROM item WHERE kind = ? AND slug_standing <> ? ORDER BY id`, kind.Work, world.SlugFixed)
	if err != nil {
		return err
	}
	for moved := slugMoved; moved == slugMoved; {
		moved = slugStayed
		for _, workID := range works {
			move, err := s.retitleWorkSlug(ctx, tx, workID)
			if err != nil {
				return err
			}
			if move == slugMoved {
				moved = slugMoved
			}
		}
	}
	return nil
}

type slugMove string

const (
	slugMoved  slugMove = "moved"
	slugStayed slugMove = "stayed"
)

func (s *Store) retitleWorkSlug(ctx context.Context, tx *sql.Tx, workID int64) (slugMove, error) {
	if err := requireAWork(ctx, tx, workID); err != nil {
		return slugStayed, err
	}
	slug, standing, err := addressOf(ctx, tx, workID)
	if err != nil || standing == world.SlugFixed {
		return slugStayed, err
	}
	title, err := s.titleInTheAddress(ctx, tx, workID)
	if err != nil || title == "" {
		return slugStayed, err
	}
	free, err := world.SlugFreeFor(ctx, tx, workID, kind.Work, Slugify(title))
	if err != nil || free == slug {
		return slugStayed, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE item SET slug = ? WHERE id = ?`, free, workID)
	return slugMoved, err
}

func addressOf(ctx context.Context, q queryer, itemID int64) (string, world.SlugStanding, error) {
	var slug string
	var standing world.SlugStanding
	err := q.QueryRowContext(ctx, `SELECT slug, slug_standing FROM item WHERE id = ?`, itemID).Scan(&slug, &standing)
	return slug, standing, err
}

func (s *Store) titleInTheAddress(ctx context.Context, tx *sql.Tx, workID int64) (string, error) {
	work, err := verdictsOf(ctx, tx, workID)
	if err != nil {
		return "", err
	}
	if english := text(work.Values, kind.FieldEnglishTitle); english != "" {
		return english, nil
	}
	versions, err := s.versionsMainFirst(ctx, tx, workID)
	if err != nil || len(versions) == 0 {
		return verdict.Title(work), err
	}
	main, err := verdictsOf(ctx, tx, versions[0])
	return verdict.Title(main), err
}
