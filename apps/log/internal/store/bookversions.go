package store

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/google/uuid"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/world"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/verdict"
)

type Placement struct {
	Work     int64
	Contains []int64
	ReadIn   int64
}

func (w *BookWriter) AddBook(ctx context.Context, edition reading.BookEdition) (int64, error) {
	handMade, err := handMadeIdentity()
	if err != nil {
		return 0, err
	}
	if _, err := w.store.put(ctx, w.tx, handMade, apFields{Kind: kind.Book, Fields: map[string]any{}}); err != nil {
		return 0, err
	}
	chosen := identityOf(record.SourceBookEdition, handMade.String())
	if _, err := w.store.put(ctx, w.tx, chosen, edition); err != nil {
		return 0, err
	}
	if err := w.store.settle(ctx, w.tx, handMade, chosen); err != nil {
		return 0, err
	}
	bookID, err := w.ItemOf(ctx, handMade)
	if err != nil {
		return 0, err
	}
	return bookID, logByAp(ctx, w.tx, bookID)
}

func (w *BookWriter) KeyOfABook(ctx context.Context, bookID int64) (record.Identity, error) {
	return w.store.keyOfABook(ctx, w.tx, bookID)
}

func (w *BookWriter) NewWork(ctx context.Context, title string) (int64, error) {
	work := identityOf(record.SourceBookWork, uuid.NewString())
	if err := w.PutClaim(ctx, work, reading.BookWork{Title: title}); err != nil {
		return 0, err
	}
	return w.ItemOf(ctx, work)
}

func (w *BookWriter) AnswerNoMatch(ctx context.Context, itemID int64, source string) error {
	return w.store.answerNoMatch(ctx, w.tx, itemID, source)
}

func (w *BookWriter) PlacementOf(ctx context.Context, bookID int64) (Placement, error) {
	return w.store.placementOfABook(ctx, w.tx, bookID)
}

func (s *Store) PlacementOf(ctx context.Context, bookID int64) (Placement, error) {
	return s.placementOfABook(ctx, s.db, bookID)
}

func (s *Store) placementOfABook(ctx context.Context, q queryer, bookID int64) (Placement, error) {
	key, err := s.keyOfABook(ctx, q, bookID)
	if err != nil {
		return Placement{}, err
	}
	var version reading.BookVersion
	if _, err := storedData(ctx, q, identityOf(record.SourceBookVersion, key.String()), &version); err != nil {
		return Placement{}, err
	}
	var placed Placement
	if placed.Work, err = s.itemNamed(ctx, q, version.Work); err != nil {
		return Placement{}, err
	}
	for _, contained := range version.Contains {
		workID, err := s.itemNamed(ctx, q, contained)
		if err != nil {
			return Placement{}, err
		}
		if workID != 0 {
			placed.Contains = append(placed.Contains, workID)
		}
	}
	placed.ReadIn, err = s.itemNamed(ctx, q, version.ReadIn)
	return placed, err
}

func (s *Store) itemNamed(ctx context.Context, q queryer, key string) (int64, error) {
	if key == "" {
		return 0, nil
	}
	id, err := record.ParseIdentity(key)
	if err != nil {
		return 0, err
	}
	itemID, err := s.itemOf(ctx, q, id)
	if errors.Is(err, ErrNotFound) {
		return 0, nil
	}
	return itemID, err
}

func (w *BookWriter) Place(ctx context.Context, bookID int64, placed Placement) error {
	key, err := w.store.keyOfABook(ctx, w.tx, bookID)
	if err != nil {
		return err
	}
	if placed.Work == 0 {
		return fmt.Errorf("%w: book %d is no version of a work yet", ErrInvalid, bookID)
	}
	placed.Contains = eachOnce(placed.Contains)
	if err := w.refuseLoops(ctx, bookID, placed); err != nil {
		return err
	}
	version := reading.BookVersion{}
	if version.Work, err = w.keyOfKind(ctx, placed.Work, kind.Work); err != nil {
		return err
	}
	for _, workID := range placed.Contains {
		contained, err := w.keyOfKind(ctx, workID, kind.Work)
		if err != nil {
			return err
		}
		version.Contains = append(version.Contains, contained)
	}
	if placed.ReadIn != 0 {
		if version.ReadIn, err = w.keyOfKind(ctx, placed.ReadIn, kind.Book); err != nil {
			return err
		}
	}
	return w.PutClaim(ctx, identityOf(record.SourceBookVersion, key.String()), version)
}

func eachOnce(ids []int64) []int64 {
	once := []int64{}
	for _, id := range ids {
		if !slices.Contains(once, id) {
			once = append(once, id)
		}
	}
	return once
}

func (w *BookWriter) keyOfKind(ctx context.Context, itemID int64, kindName string) (string, error) {
	k, err := lookupKind(ctx, w.tx, itemID)
	if err != nil {
		return "", err
	}
	if k.Name != kindName {
		return "", fmt.Errorf("%w: item %d is a %s, not a %s", ErrInvalid, itemID, k.Name, kindName)
	}
	key, err := w.store.keyOf(ctx, w.tx, itemID)
	return key.String(), err
}

type insideOf map[int64][]int64

func (w *BookWriter) refuseLoops(ctx context.Context, bookID int64, placed Placement) error {
	rows, err := w.tx.QueryContext(ctx, `SELECT from_id, type, to_id FROM relation WHERE type IN (?, ?, ?)`, kind.LinkVersionOf, kind.LinkContains, kind.LinkReadIn)
	if err != nil {
		return err
	}
	type link struct {
		from     int64
		linkType string
		to       int64
	}
	links := []link{}
	workOf := map[int64]int64{}
	for rows.Next() {
		var l link
		if err := rows.Scan(&l.from, &l.linkType, &l.to); err != nil {
			rows.Close()
			return err
		}
		if l.from == bookID {
			continue
		}
		if l.linkType == kind.LinkVersionOf {
			workOf[l.from] = l.to
		}
		links = append(links, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	workOf[bookID] = placed.Work
	for _, contained := range placed.Contains {
		links = append(links, link{from: bookID, linkType: kind.LinkContains, to: contained})
	}
	if placed.ReadIn != 0 {
		links = append(links, link{from: bookID, linkType: kind.LinkReadIn, to: placed.ReadIn})
	}
	inside := insideOf{}
	for _, l := range links {
		switch l.linkType {
		case kind.LinkContains:
			inside.add(workOf[l.from], l.to)
		case kind.LinkReadIn:
			inside.add(workOf[l.to], workOf[l.from])
		}
	}
	if inside.loops() {
		return fmt.Errorf("%w: a book cannot hold its own work, nor be read in itself or in what it holds", ErrInvalid)
	}
	return nil
}

func (in insideOf) add(outer, inner int64) {
	if outer != 0 && inner != 0 {
		in[outer] = append(in[outer], inner)
	}
}

func (in insideOf) loops() bool {
	visiting, done := map[int64]bool{}, map[int64]bool{}
	var reachesItself func(work int64) bool
	reachesItself = func(work int64) bool {
		if done[work] {
			return false
		}
		if visiting[work] {
			return true
		}
		visiting[work] = true
		for _, inner := range in[work] {
			if reachesItself(inner) {
				return true
			}
		}
		done[work] = true
		return false
	}
	for _, outer := range slices.Sorted(maps.Keys(in)) {
		if reachesItself(outer) {
			return true
		}
	}
	return false
}

type JoinedWorks struct {
	WorkID      int64
	Title       string
	GaveWay     []GivenWay
	GoneAddress string
	Address     string
}

func (w *BookWriter) JoinWorks(ctx context.Context, from, to int64) (JoinedWorks, error) {
	joined := JoinedWorks{WorkID: to}
	for _, workID := range []int64{from, to} {
		if err := requireAWork(ctx, w.tx, workID); err != nil {
			return joined, err
		}
	}
	if from == to {
		return joined, nil
	}
	said, err := w.whatApSaidOf(ctx, from, to)
	if err != nil {
		return joined, err
	}
	moving, err := w.store.versionsLoggedThenOldestFirst(ctx, w.tx, from)
	if err != nil {
		return joined, err
	}
	for _, bookID := range moving {
		placed, err := w.PlacementOf(ctx, bookID)
		if err != nil {
			return joined, err
		}
		placed.Work = to
		if err := w.Place(ctx, bookID, placed); err != nil {
			return joined, err
		}
	}
	if err := w.carryApsTitles(ctx, from, to, moving); err != nil {
		return joined, err
	}
	if joined.GoneAddress, err = w.foldWorkLeftEmpty(ctx, from, to); err != nil {
		return joined, err
	}
	if joined.GaveWay, err = w.gaveWay(ctx, said, to); err != nil {
		return joined, err
	}
	shown, err := verdictsOf(ctx, w.tx, to)
	if err != nil {
		return joined, err
	}
	if joined.Title, err = w.titleApKnowsItBy(ctx, to, shown); err != nil {
		return joined, err
	}
	joined.Address, _, err = addressOf(ctx, w.tx, to)
	return joined, err
}

func (w *BookWriter) Separate(ctx context.Context, bookID int64) error {
	placed, err := w.PlacementOf(ctx, bookID)
	if err != nil {
		return err
	}
	left := placed.Work
	title, err := w.TitleOf(ctx, bookID)
	if err != nil {
		return err
	}
	if placed.Work, err = w.NewWork(ctx, title); err != nil {
		return err
	}
	if err := w.AnswerNoMatch(ctx, placed.Work, record.SourceWikidata); err != nil {
		return err
	}
	if err := w.Place(ctx, bookID, placed); err != nil || left == 0 {
		return err
	}
	_, err = w.foldWorkLeftEmpty(ctx, left, placed.Work)
	return err
}

func (w *BookWriter) foldWorkLeftEmpty(ctx context.Context, from, into int64) (gone string, err error) {
	left, err := w.store.versionsLoggedThenOldestFirst(ctx, w.tx, from)
	if err != nil || len(left) > 0 {
		return "", err
	}
	versions, err := w.store.versionsMainFirst(ctx, w.tx, into)
	if err != nil {
		return "", err
	}
	if err := w.carryApsTitles(ctx, from, into, versions); err != nil {
		return "", err
	}
	if err := w.holdInsteadOf(ctx, from, into); err != nil {
		return "", err
	}
	slug, standing, err := addressOf(ctx, w.tx, from)
	if err != nil {
		return "", err
	}
	edits, err := w.store.dropClaimsOf(ctx, w.tx, from)
	if err != nil {
		return "", err
	}
	if err := world.FoldAddress(ctx, w.tx, into, from); err != nil {
		return "", err
	}
	if err := w.store.settle(ctx, w.tx, edits...); err != nil {
		return "", err
	}
	kept, _, err := addressOf(ctx, w.tx, into)
	if err != nil || standing != world.SlugFixed || slug == kept {
		return "", err
	}
	return slug, nil
}

func (w *BookWriter) holdInsteadOf(ctx context.Context, from, into int64) error {
	collections, err := w.store.itemIDsWith(ctx, w.tx, `SELECT DISTINCT from_id FROM relation WHERE type = ? AND to_id = ? ORDER BY from_id`, kind.LinkContains, from)
	if err != nil {
		return err
	}
	for _, bookID := range collections {
		placed, err := w.PlacementOf(ctx, bookID)
		if err != nil {
			return err
		}
		for i, workID := range placed.Contains {
			if workID == from {
				placed.Contains[i] = into
			}
		}
		if err := w.Place(ctx, bookID, placed); err != nil {
			return err
		}
	}
	return nil
}

func (w *BookWriter) carryApsTitles(ctx context.Context, from, to int64, moved []int64) error {
	leaving, err := w.store.apsOwnFields(ctx, w.tx, from)
	if err != nil || len(leaving) == 0 {
		return err
	}
	staying, err := w.store.apsOwnFields(ctx, w.tx, to)
	if err != nil {
		return err
	}
	versions, err := w.store.versionsMainFirst(ctx, w.tx, to)
	if err != nil {
		return err
	}
	mainMoved := len(versions) > 0 && slices.Contains(moved, versions[0])
	carried, cleared := map[string]any{}, map[string]any{}
	for field, value := range leaving {
		cleared[field] = nil
		if _, kept := staying[field]; !kept || mainMoved {
			carried[field] = value
		}
	}
	if err := w.store.changeOverride(ctx, w.tx, from, cleared); err != nil {
		return err
	}
	return w.store.changeOverride(ctx, w.tx, to, carried)
}

func (s *Store) apsOwnFields(ctx context.Context, q queryer, itemID int64) (map[string]any, error) {
	id, err := s.overrideOf(ctx, q, itemID)
	if err != nil {
		return nil, err
	}
	override := apFields{}
	if _, err := storedData(ctx, q, id, &override); err != nil {
		return nil, err
	}
	return override.Fields, nil
}

func (w *BookWriter) TitleOf(ctx context.Context, itemID int64) (string, error) {
	shown, err := verdictsOf(ctx, w.tx, itemID)
	return verdict.Title(shown), err
}

func (s *Store) CollectionsHolding(ctx context.Context) (map[int64][]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT to_id, from_id FROM relation WHERE type = ? ORDER BY to_id, from_id`, kind.LinkContains)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	holding := map[int64][]int64{}
	for rows.Next() {
		var workID, bookID int64
		if err := rows.Scan(&workID, &bookID); err != nil {
			return nil, err
		}
		holding[workID] = append(holding[workID], bookID)
	}
	return holding, rows.Err()
}
