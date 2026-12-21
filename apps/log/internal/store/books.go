package store

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/verdict"
)

func (s *Store) VersionsOf(ctx context.Context, workID int64) ([]int64, error) {
	versions, err := s.versionsLoggedThenOldestFirst(ctx, s.db, workID)
	if err != nil || len(versions) == 0 {
		return versions, err
	}
	main, err := s.mainVersionAmong(ctx, workID, versions)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(versions, func(a, b int64) int { return cmp.Compare(mainFirst(a, main), mainFirst(b, main)) })
	return versions, nil
}

func mainFirst(bookID, main int64) int {
	if bookID == main {
		return 0
	}
	return 1
}

func (s *Store) mainVersionAmong(ctx context.Context, workID int64, versions []int64) (int64, error) {
	chosen, err := s.chosenMainVersion(ctx, s.db, workID)
	if err == nil || !errors.Is(err, ErrNotFound) {
		return chosen, err
	}
	speaking, err := s.publicOrder(ctx, kind.Book, EveryShown)
	if err != nil {
		return 0, err
	}
	for _, version := range versions {
		if slices.Contains(speaking, version) {
			return version, nil
		}
	}
	return versions[0], nil
}

func (s *Store) SetMainVersion(ctx context.Context, bookID int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := lookupKind(ctx, tx, bookID); err != nil {
			return err
		}
		works, err := s.worksOf(ctx, tx, bookID)
		if err != nil {
			return err
		}
		if len(works) == 0 {
			return fmt.Errorf("%w: item %d is not a version of a work", ErrInvalid, bookID)
		}
		return s.chooseMainVersion(ctx, tx, works[0], bookID, reading.MainByAP)
	})
}

func (s *Store) chooseMainVersion(ctx context.Context, tx *sql.Tx, workID, bookID int64, chosenBy reading.MainChosenBy) error {
	workKey, err := s.keyOf(ctx, tx, workID)
	if err != nil {
		return err
	}
	bookKey, err := s.keyOf(ctx, tx, bookID)
	if err != nil {
		return err
	}
	choice := identityOf(record.SourceMainVersion, workKey.String())
	earlier, err := claimsFrom(ctx, tx, workID, []string{record.SourceMainVersion}, choice)
	if err != nil {
		return err
	}
	if err := s.takeOffTheItem(ctx, tx, earlier); err != nil {
		return err
	}
	if _, err := s.put(ctx, tx, choice, reading.MainVersion{Book: bookKey.String(), ChosenBy: chosenBy}); err != nil {
		return err
	}
	return s.settle(ctx, tx, choice)
}

var linkTypesOfABookVersion = []string{kind.LinkVersionOf, kind.LinkContains, kind.LinkReadIn}

func notSetByABookVersion(linkType string) error {
	if slices.Contains(linkTypesOfABookVersion, linkType) {
		return fmt.Errorf("%w: only a book's version record sets its %s links", ErrInvalid, linkType)
	}
	return nil
}

func (s *Store) worksOf(ctx context.Context, q queryer, bookID int64) ([]int64, error) {
	return s.itemIDsWith(ctx, q, `SELECT to_id FROM relation WHERE type = ? AND from_id = ? ORDER BY to_id`, kind.LinkVersionOf, bookID)
}

func (s *Store) versionsLoggedThenOldestFirst(ctx context.Context, q queryer, workID int64) ([]int64, error) {
	return s.itemIDsWith(ctx, q, `
		SELECT from_id FROM relation WHERE type = ? AND to_id = ?
		ORDER BY from_id NOT IN (SELECT item_id FROM shown_entry), from_id`, kind.LinkVersionOf, workID)
}

const mainVersionsChosen = `
	SELECT w.item_id, b.item_id
	FROM item_identity w
	JOIN record_claim c ON c.source = w.source AND c.external_id = w.external_id
	JOIN record_reading r ON r.source = w.source AND r.external_id = w.external_id
	JOIN item_identity b
	  ON b.source = substr(json_extract(r.reading, '$.book'), 1, instr(json_extract(r.reading, '$.book'), ':') - 1)
	 AND b.external_id = substr(json_extract(r.reading, '$.book'), instr(json_extract(r.reading, '$.book'), ':') + 1)
	WHERE w.source = ?
	  AND EXISTS (SELECT 1 FROM relation v WHERE v.type = ? AND v.from_id = b.item_id AND v.to_id = w.item_id)`

const apsNewestChoiceThenTheOldestRating = `
	ORDER BY json_extract(r.reading, '$.chosen_by') = ? DESC,
	         CASE WHEN json_extract(r.reading, '$.chosen_by') = ? THEN c.changed_at END DESC,
	         c.changed_at, c.external_id`

func (s *Store) chosenMainVersion(ctx context.Context, q queryer, workID int64) (int64, error) {
	chosen, err := chosenMainVersions(ctx, q, " AND w.item_id = ?", workID)
	if err != nil {
		return 0, err
	}
	main, found := chosen[workID]
	if !found {
		return 0, ErrNotFound
	}
	return main, nil
}

func chosenMainVersions(ctx context.Context, q queryer, narrowed string, narrowedArgs ...any) (map[int64]int64, error) {
	args := append([]any{record.SourceMainVersion, kind.LinkVersionOf}, narrowedArgs...)
	args = append(args, reading.MainByAP, reading.MainByAP)
	rows, err := q.QueryContext(ctx, mainVersionsChosen+narrowed+apsNewestChoiceThenTheOldestRating, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	mainOf := map[int64]int64{}
	for rows.Next() {
		var workID, bookID int64
		if err := rows.Scan(&workID, &bookID); err != nil {
			return nil, err
		}
		if _, decided := mainOf[workID]; !decided {
			mainOf[workID] = bookID
		}
	}
	return mainOf, rows.Err()
}

func (s *Store) rankOnlyTheMainVersionBeside(ctx context.Context, tx *sql.Tx, k kind.Kind, itemID int64) error {
	if k.Name != kind.Book {
		return nil
	}
	works, err := s.worksOf(ctx, tx, itemID)
	if err != nil {
		return err
	}
	return s.rankOnlyTheMainVersions(ctx, tx, works)
}

func (s *Store) rankOnlyTheMainVersionsAfter(ctx context.Context, tx *sql.Tx, dirty []record.Identity) error {
	changed := []int64{}
	for _, id := range dirty {
		works, err := s.worksTouchedBy(ctx, tx, id)
		if err != nil {
			return err
		}
		changed = append(changed, works...)
	}
	slices.Sort(changed)
	return s.rankOnlyTheMainVersions(ctx, tx, slices.Compact(changed))
}

func (s *Store) worksTouchedBy(ctx context.Context, tx *sql.Tx, id record.Identity) ([]int64, error) {
	if !slices.Contains([]string{record.SourceBookVersion, record.SourceBookWork, record.SourceMainVersion}, id.Source) {
		return nil, nil
	}
	itemID, err := s.itemOf(ctx, tx, id)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil || id.Source != record.SourceBookVersion {
		return []int64{itemID}, err
	}
	works, err := s.worksOf(ctx, tx, itemID)
	if err != nil {
		return nil, err
	}
	speakingFor, err := s.worksNamingAsMain(ctx, tx, itemID)
	return slices.Concat(works, speakingFor), err
}

func (s *Store) worksNamingAsMain(ctx context.Context, q queryer, bookID int64) ([]int64, error) {
	return s.itemIDsWith(ctx, q, `
		SELECT DISTINCT w.item_id FROM item_identity b
		JOIN record_reading r ON r.source = ? AND json_extract(r.reading, '$.book') = b.source || ':' || b.external_id
		JOIN item_identity w ON w.source = r.source AND w.external_id = r.external_id
		WHERE b.item_id = ?`, record.SourceMainVersion, bookID)
}

func (s *Store) rankOnlyTheMainVersions(ctx context.Context, tx *sql.Tx, workIDs []int64) error {
	for _, workID := range workIDs {
		if err := s.rankOnlyTheMainVersion(ctx, tx, workID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) rankOnlyTheMainVersion(ctx context.Context, tx *sql.Tx, workID int64) error {
	main, err := s.chosenMainVersion(ctx, tx, workID)
	if errors.Is(err, ErrNotFound) {
		return s.chooseTheFirstRated(ctx, tx, workID)
	}
	if err != nil {
		return err
	}
	book, _ := kind.Get(kind.Book)
	versions, err := s.versionsLoggedThenOldestFirst(ctx, tx, workID)
	if err != nil {
		return err
	}
	for _, version := range versions {
		if version == main {
			continue
		}
		if err := leaveRanking(ctx, tx, book, version); err != nil {
			return err
		}
	}
	_, placed, err := currentSpot(ctx, tx, main, book.RankedAxis)
	if err != nil || placed {
		return err
	}
	return joinRankingAtBottom(ctx, tx, book, main)
}

func (s *Store) chooseTheFirstRated(ctx context.Context, tx *sql.Tx, workID int64) error {
	rated, err := s.itemIDsWith(ctx, tx, `
		SELECT r.from_id FROM relation r JOIN score s ON s.item_id = r.from_id
		WHERE r.type = ? AND r.to_id = ?
		GROUP BY r.from_id ORDER BY max(s.position IS NOT NULL) DESC, r.from_id LIMIT 1`, kind.LinkVersionOf, workID)
	if err != nil || len(rated) == 0 {
		return err
	}
	return s.chooseMainVersion(ctx, tx, workID, rated[0], reading.MainByFirstRating)
}

func holdsBooks(kindName string) bool {
	return kindName == kind.Book || kindName == everyKind
}

func (s *Store) versionsNotAskedToScore(ctx context.Context) ([]int64, error) {
	mainOf, err := chosenMainVersions(ctx, s.db, "")
	if err != nil {
		return nil, err
	}
	logged, err := s.itemIDs(ctx, `SELECT e.item_id FROM shown_entry e JOIN item i ON i.id = e.item_id WHERE i.kind = ?`, kind.Book)
	if err != nil {
		return nil, err
	}
	maps.DeleteFunc(mainOf, func(_, main int64) bool { return !slices.Contains(logged, main) })
	toScore, toScoreArgs := inStatusToScore()
	rows, err := s.db.QueryContext(ctx, `
		SELECT r.to_id, i.id FROM relation r
		JOIN item i ON i.id = r.from_id
		JOIN entry_status st ON st.item_id = i.id
		WHERE r.type = ? AND `+shownItems+` AND `+toScore+` AND NOT `+scoredByAp+`
		ORDER BY r.to_id, i.id`, append([]any{kind.LinkVersionOf}, toScoreArgs...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	unasked := []int64{}
	for rows.Next() {
		var workID, bookID int64
		if err := rows.Scan(&workID, &bookID); err != nil {
			return nil, err
		}
		asked, decided := mainOf[workID]
		if !decided {
			mainOf[workID], asked = bookID, bookID
		}
		if asked != bookID {
			unasked = append(unasked, bookID)
		}
	}
	return unasked, rows.Err()
}

func (s *Store) oneVersionPerWork(ctx context.Context, kindName string, reach Reach, order []int64) ([]int64, error) {
	if len(order) == 0 || !holdsBooks(kindName) {
		return order, nil
	}
	shown := order
	if reach != EveryShown {
		var err error
		if shown, err = s.readPublicOrder(ctx, kindName, EveryShown); err != nil {
			return nil, err
		}
	}
	workOf, err := s.workOfEachVersion(ctx)
	if err != nil {
		return nil, err
	}
	mainOf, err := chosenMainVersions(ctx, s.db, "")
	if err != nil {
		return nil, err
	}
	speaking := map[int64]int64{}
	for _, id := range slices.Sorted(slices.Values(shown)) {
		workID, isVersion := workOf[id]
		if !isVersion {
			continue
		}
		if _, spoken := speaking[workID]; !spoken || mainOf[workID] == id {
			speaking[workID] = id
		}
	}
	return slices.DeleteFunc(slices.Clone(order), func(id int64) bool {
		workID, isVersion := workOf[id]
		return isVersion && speaking[workID] != id
	}), nil
}

func (s *Store) workOfEachVersion(ctx context.Context) (map[int64]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT from_id, min(to_id) FROM relation WHERE type = ? GROUP BY from_id`, kind.LinkVersionOf)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	workOf := map[int64]int64{}
	for rows.Next() {
		var bookID, workID int64
		if err := rows.Scan(&bookID, &workID); err != nil {
			return nil, err
		}
		workOf[bookID] = workID
	}
	return workOf, rows.Err()
}

type KnownBook struct {
	ItemID     int64
	Key        record.Identity
	Rows       []record.Identity
	RowISBN    string
	RowTitle   string
	RowAuthors []string
	RowFormat  reading.Format
	ISBN       string
	Title      string
	Authors    []string
	Format     reading.Format
	WorkID     int64
	DateAdded  string
	Dismissal  DismissalChange
}

func (s *Store) KnownBooks(ctx context.Context, rowSource string) ([]KnownBook, error) {
	known, err := s.booksAsShown(ctx)
	if err != nil {
		return nil, err
	}
	workOf, err := s.workOfEachVersion(ctx)
	if err != nil {
		return nil, err
	}
	rowsOf, err := s.siteRowsOldestFirst(ctx, rowSource)
	if err != nil {
		return nil, err
	}
	for i := range known {
		known[i].WorkID = workOf[known[i].ItemID]
		for _, row := range rowsOf[known[i].ItemID] {
			known[i].add(row)
		}
	}
	return known, nil
}

func (s *Store) booksAsShown(ctx context.Context) ([]KnownBook, error) {
	book, _ := kind.Get(kind.Book)
	rows, err := s.db.QueryContext(ctx, `
		SELECT i.id, coalesce(v.verdicts, '{}'), (
			SELECT k.source || ':' || k.external_id FROM item_identity k WHERE k.item_id = i.id ORDER BY k.id LIMIT 1),
			CASE WHEN EXISTS (SELECT 1 FROM dismissal d WHERE d.item_id = i.id) THEN ? ELSE ? END
		FROM item i
		LEFT JOIN item_verdict v ON v.item_id = i.id
		WHERE i.kind = ? ORDER BY i.id`, Dismissed, Kept, kind.Book)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	known := []KnownBook{}
	for rows.Next() {
		var itemID int64
		var stored, storedKey string
		var dismissal DismissalChange
		if err := rows.Scan(&itemID, &stored, &storedKey, &dismissal); err != nil {
			return nil, err
		}
		key, err := record.ParseIdentity(storedKey)
		if err != nil {
			return nil, fmt.Errorf("key of item %d: %w", itemID, err)
		}
		shown, err := verdict.DecodeVerdicts(book, json.RawMessage(stored))
		if err != nil {
			return nil, fmt.Errorf("verdicts of item %d: %w", itemID, err)
		}
		authors, _ := shown.Values["authors"].([]string)
		known = append(known, KnownBook{
			ItemID:    itemID,
			Key:       key,
			ISBN:      text(shown.Values, "isbn"),
			Title:     text(shown.Values, kind.FieldTitle),
			Authors:   authors,
			Format:    reading.Format(text(shown.Values, "format")),
			Dismissal: dismissal,
		})
	}
	return known, rows.Err()
}

type siteRow struct {
	identity  record.Identity
	said      reading.BookSiteRow
	dateAdded string
}

func (b *KnownBook) add(row siteRow) {
	b.Rows = append(b.Rows, row.identity)
	b.RowISBN, b.RowTitle, b.RowAuthors, b.RowFormat = row.said.ISBN, row.said.Title, row.said.Authors, row.said.Format
	b.DateAdded = row.dateAdded
}

func (s *Store) siteRowsOldestFirst(ctx context.Context, rowSource string) (map[int64][]siteRow, error) {
	book, _ := kind.Get(kind.Book)
	args := []any{}
	for _, take := range book.Takes {
		args = append(args, take.Source)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT i.item_id, c.external_id, coalesce(r.reading, '{}'), coalesce(json_extract(t.reading, '$.date_added'), '')
		FROM item_identity i
		JOIN record_claim c ON c.source = i.source AND c.external_id = i.external_id
		LEFT JOIN record_reading r ON r.source = c.source AND r.external_id = c.external_id
		LEFT JOIN record_reading t ON t.source IN (`+placeholders(len(args))+`) AND t.external_id = c.source || ':' || c.external_id
		WHERE c.source = ?
		ORDER BY c.changed_at, c.external_id`, append(args, rowSource)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rowsOf := map[int64][]siteRow{}
	for rows.Next() {
		var itemID int64
		var stored string
		row := siteRow{identity: record.Identity{Source: rowSource}}
		if err := rows.Scan(&itemID, &row.identity.ExternalID, &stored, &row.dateAdded); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(stored), &row.said); err != nil {
			return nil, fmt.Errorf("reading of %s: %w", row.identity, err)
		}
		rowsOf[itemID] = append(rowsOf[itemID], row)
	}
	return rowsOf, rows.Err()
}

type BookEditionStanding string

const (
	EditionGuessed BookEditionStanding = "guessed"
	EditionChosen  BookEditionStanding = "chosen"
)

type EditionNow struct {
	Standing BookEditionStanding
	Edition  reading.BookEdition
	Record   json.RawMessage
}

func (s *Store) EditionOf(ctx context.Context, bookID int64, rowSources []string) (EditionNow, error) {
	key, err := s.keyOfABook(ctx, s.db, bookID)
	if err != nil {
		return EditionNow{}, err
	}
	now := EditionNow{Standing: EditionChosen}
	var stored string
	err = s.db.QueryRowContext(ctx, `SELECT data FROM record_claim WHERE source = ? AND external_id = ?`, record.SourceFinna, key.String()).Scan(&stored)
	if err != nil && !isNoRows(err) {
		return EditionNow{}, err
	}
	now.Record = json.RawMessage(stored)
	chosen, err := storedData(ctx, s.db, identityOf(record.SourceBookEdition, key.String()), &now.Edition)
	if err != nil || chosen == present {
		return now, err
	}
	now.Standing = EditionGuessed
	row, err := s.newestSiteRow(ctx, bookID, rowSources)
	if err != nil {
		return EditionNow{}, err
	}
	now.Edition = reading.BookEdition{Title: row.Title, Translators: row.Translators, ISBN: row.ISBN, Format: row.Format, ChosenOn: reading.EditionFromBookSite}
	if now.Edition.Title == "" {
		shown, err := verdictsOf(ctx, s.db, bookID)
		if err != nil {
			return EditionNow{}, err
		}
		now.Edition.Title = verdict.Title(shown)
	}
	return now, nil
}

func (s *Store) newestSiteRow(ctx context.Context, bookID int64, rowSources []string) (reading.BookSiteRow, error) {
	var row reading.BookSiteRow
	if len(rowSources) == 0 {
		return row, nil
	}
	var stored string
	err := s.db.QueryRowContext(ctx, `
		SELECT c.data FROM record_claim c JOIN item_identity i ON i.source = c.source AND i.external_id = c.external_id
		WHERE i.item_id = ? AND c.source IN (`+placeholders(len(rowSources))+`)
		ORDER BY c.changed_at DESC, c.external_id DESC LIMIT 1`, append([]any{bookID}, stringsAsArgs(rowSources)...)...).Scan(&stored)
	if isNoRows(err) {
		return row, nil
	}
	if err != nil {
		return row, err
	}
	return row, json.Unmarshal([]byte(stored), &row)
}

type Surroundings struct {
	WorkID   int64
	Versions []int64
	Contents []int64
	ReadIn   int64
	AlsoIn   []int64
}

func (s *Store) SurroundingsOf(ctx context.Context, bookID int64) (Surroundings, error) {
	placed, err := s.PlacementOf(ctx, bookID)
	if err != nil {
		return Surroundings{}, err
	}
	around := Surroundings{WorkID: placed.Work, Contents: placed.Contains, ReadIn: placed.ReadIn, Versions: []int64{}, AlsoIn: []int64{}}
	if placed.Work == 0 {
		return around, nil
	}
	if around.Versions, err = s.VersionsOf(ctx, placed.Work); err != nil {
		return around, err
	}
	around.AlsoIn, err = s.itemIDsWith(ctx, s.db, `SELECT from_id FROM relation WHERE type = ? AND to_id = ? ORDER BY from_id`, kind.LinkContains, placed.Work)
	return around, err
}

var claimsOfABookByHand = []string{record.SourceBookEdition, record.SourceBookCredits, record.SourceBookVersion, record.SourceFinna}

func isABooksOwnClaim(k kind.Kind, id record.Identity) bool {
	return k.Name == kind.Book && slices.Contains(claimsOfABookByHand, id.Source)
}

func (s *Store) deleteWorksLeftEmpty(ctx context.Context, tx *sql.Tx, works []int64) error {
	for _, workID := range works {
		var linked int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM relation WHERE to_id = ?`, workID).Scan(&linked); err != nil {
			return err
		}
		if linked > 0 {
			continue
		}
		edits, err := s.dropClaimsOf(ctx, tx, workID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM item WHERE id = ?`, workID); err != nil {
			return err
		}
		if err := s.settle(ctx, tx, edits...); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) dropClaimsOf(ctx context.Context, tx *sql.Tx, itemID int64) (edits []record.Identity, err error) {
	claims, err := claimsOn(ctx, tx, itemID)
	if err != nil {
		return nil, err
	}
	key, err := s.keyOf(ctx, tx, itemID)
	if err != nil {
		return nil, err
	}
	if edits, err = linkEditsNaming(ctx, tx, key); err != nil {
		return nil, err
	}
	for _, id := range append(claims, edits...) {
		if _, err := s.records.RemoveClaim(ctx, tx, id); err != nil {
			return nil, err
		}
	}
	return edits, nil
}

func StaysPrivate(kindName, status string) bool {
	return kindName == kind.Book && status == kind.Want
}

func notAWantedBook() (string, []any) {
	return "NOT (i.kind = ? AND st.status = ?)", []any{kind.Book, kind.Want}
}

func creditedOnTheItem() (string, []any) {
	return "(r.type = ? OR (r.type = ? AND i.kind = ?))", []any{kind.LinkBy, kind.LinkWith, kind.Book}
}

func (s *Store) AuthorsOf(ctx context.Context, bookID int64) ([]int64, error) {
	return s.itemIDs(ctx, `
		SELECT to_id FROM relation WHERE from_id = ? AND type IN (?, ?)
		ORDER BY type = ? DESC, to_id`, bookID, kind.LinkBy, kind.LinkWith, kind.LinkBy)
}

type BookAddress struct {
	Slug   string
	Anchor string
}

func (s *Store) BookAddresses(ctx context.Context, bookIDs []int64) (map[int64]BookAddress, error) {
	addresses := map[int64]BookAddress{}
	if len(bookIDs) == 0 {
		return addresses, nil
	}
	speakers, err := s.publicOrder(ctx, kind.Book, EveryShown)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT r.from_id, w.slug, b.slug FROM relation r
		JOIN item w ON w.id = r.to_id
		JOIN item b ON b.id = r.from_id
		WHERE r.type = ? AND r.from_id IN (`+placeholders(len(bookIDs))+`)`, append([]any{kind.LinkVersionOf}, int64sAsArgs(bookIDs)...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var bookID int64
		var address BookAddress
		var own string
		if err := rows.Scan(&bookID, &address.Slug, &own); err != nil {
			return nil, err
		}
		if !slices.Contains(speakers, bookID) {
			address.Anchor = own
		}
		addresses[bookID] = address
	}
	return addresses, rows.Err()
}

type Contained struct {
	Work    int64
	Speaker int64
}

type PublicBook struct {
	Work     int64
	Versions []int64
	Contents []Contained
	AlsoIn   []int64
}

func (s *Store) PublicBookAt(ctx context.Context, workSlug string) (PublicBook, error) {
	var book PublicBook
	err := s.db.QueryRowContext(ctx, `SELECT id FROM item WHERE kind = ? AND slug = ?`, kind.Work, workSlug).Scan(&book.Work)
	if isNoRows(err) {
		return book, ErrNotFound
	}
	if err != nil {
		return book, err
	}
	shown, err := s.readPublicOrder(ctx, kind.Book, EveryShown)
	if err != nil {
		return book, err
	}
	if book.Versions, err = s.shownVersionsOf(ctx, book.Work, shown); err != nil {
		return book, err
	}
	if len(book.Versions) == 0 {
		return book, ErrNotFound
	}
	if book.Contents, err = s.contentsShownWith(ctx, book.Versions, shown); err != nil {
		return book, err
	}
	book.AlsoIn, err = s.collectionsShownHolding(ctx, book.Work, book.Versions, shown)
	return book, err
}

func (s *Store) shownVersionsOf(ctx context.Context, workID int64, shown []int64) ([]int64, error) {
	versions, err := s.VersionsOf(ctx, workID)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(versions, func(id int64) bool { return !slices.Contains(shown, id) }), nil
}

func (s *Store) contentsShownWith(ctx context.Context, versions, shown []int64) ([]Contained, error) {
	contents := []Contained{}
	listed := map[int64]struct{}{}
	for _, version := range versions {
		placed, err := s.PlacementOf(ctx, version)
		if err != nil {
			return nil, err
		}
		for _, workID := range placed.Contains {
			if _, already := listed[workID]; already {
				continue
			}
			listed[workID] = struct{}{}
			speaking, err := s.shownVersionsOf(ctx, workID, shown)
			if err != nil {
				return nil, err
			}
			contained := Contained{Work: workID}
			if len(speaking) > 0 {
				contained.Speaker = speaking[0]
			}
			contents = append(contents, contained)
		}
	}
	return contents, nil
}

func (s *Store) collectionsShownHolding(ctx context.Context, workID int64, versions, shown []int64) ([]int64, error) {
	holders, err := s.itemIDs(ctx, `
		SELECT from_id FROM relation WHERE type = ? AND to_id = ?
		UNION SELECT to_id FROM relation WHERE type = ? AND from_id IN (`+placeholders(len(versions))+`)
		ORDER BY 1`, append([]any{kind.LinkContains, workID, kind.LinkReadIn}, int64sAsArgs(versions)...)...)
	if err != nil {
		return nil, err
	}
	speakers, err := s.publicOrder(ctx, kind.Book, EveryShown)
	if err != nil {
		return nil, err
	}
	workOf, err := s.workOfEachVersion(ctx)
	if err != nil {
		return nil, err
	}
	chosen := map[int64]int64{}
	order := []int64{}
	for _, holder := range holders {
		if !slices.Contains(shown, holder) {
			continue
		}
		collection := workOf[holder]
		earlier, seen := chosen[collection]
		if !seen {
			order = append(order, collection)
		}
		if !seen || (!slices.Contains(speakers, earlier) && slices.Contains(speakers, holder)) {
			chosen[collection] = holder
		}
	}
	alsoIn := []int64{}
	for _, collection := range order {
		alsoIn = append(alsoIn, chosen[collection])
	}
	return alsoIn, nil
}

func (s *Store) attachWorkSlugs(ctx context.Context, ids []int64, byID map[int64]*ItemView) error {
	if len(ids) == 0 {
		return nil
	}
	return forChunks(ids, func(chunk []int64) error {
		rows, err := s.db.QueryContext(ctx, `
			SELECT r.from_id, w.slug FROM relation r JOIN item w ON w.id = r.to_id
			WHERE r.type = ? AND r.from_id IN (`+placeholders(len(chunk))+`)`, append([]any{kind.LinkVersionOf}, int64sAsArgs(chunk)...)...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var bookID int64
			var slug string
			if err := rows.Scan(&bookID, &slug); err != nil {
				return err
			}
			byID[bookID].WorkSlug = slug
		}
		return rows.Err()
	})
}

func (s *Store) authorsShownThroughTheirBooks(ctx context.Context) (string, []any, error) {
	books, err := s.readPublicOrder(ctx, kind.Book, EveryShown)
	if err != nil {
		return "", nil, err
	}
	return `(i.kind != ? OR e.visibility = ? OR EXISTS (
		SELECT 1 FROM relation ar WHERE ar.to_id = i.id AND ar.type IN (?, ?)
		AND ar.from_id IN (` + placeholders(len(books)) + `)))`,
		append([]any{kind.Author, Public, kind.LinkBy, kind.LinkWith}, int64sAsArgs(books)...), nil
}

type WantedWork struct {
	Speaker   int64
	Shown     int64
	DecidedAt string
}

func (s *Store) ReadingList(ctx context.Context) ([]WantedWork, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT i.id, coalesce(st.decided_at, '') FROM item i
		JOIN entry e ON e.item_id = i.id
		JOIN entry_status st ON st.item_id = i.id
		WHERE i.kind = ? AND st.status = ? AND e.visibility <> ? AND `+shownItems+`
		ORDER BY coalesce(st.decided_at, '') DESC, i.id`, kind.Book, kind.Want, Private)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	wanted := []int64{}
	decidedAt := map[int64]string{}
	for rows.Next() {
		var id int64
		var at string
		if err := rows.Scan(&id, &at); err != nil {
			return nil, err
		}
		wanted, decidedAt[id] = append(wanted, id), at
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return s.oneWantedRowPerWork(ctx, wanted, decidedAt)
}

func (s *Store) oneWantedRowPerWork(ctx context.Context, wantedNewestFirst []int64, decidedAt map[int64]string) ([]WantedWork, error) {
	workOf, err := s.workOfEachVersion(ctx)
	if err != nil {
		return nil, err
	}
	shown, err := s.readPublicOrder(ctx, kind.Book, EveryShown)
	if err != nil {
		return nil, err
	}
	list := []WantedWork{}
	listed := map[int64]struct{}{}
	for _, id := range wantedNewestFirst {
		workID, hasWork := workOf[id]
		if _, already := listed[workID]; already && hasWork {
			continue
		}
		row := WantedWork{Speaker: id, DecidedAt: decidedAt[id]}
		if hasWork {
			listed[workID] = struct{}{}
			if row, err = s.rowOfWantedWork(ctx, workID, wantedNewestFirst, shown, row); err != nil {
				return nil, err
			}
		}
		list = append(list, row)
	}
	return list, nil
}

func (s *Store) rowOfWantedWork(ctx context.Context, workID int64, wanted, shown []int64, row WantedWork) (WantedWork, error) {
	versions, err := s.VersionsOf(ctx, workID)
	if err != nil {
		return row, err
	}
	if i := slices.IndexFunc(versions, func(v int64) bool { return slices.Contains(wanted, v) }); i >= 0 {
		row.Speaker = versions[i]
	}
	if i := slices.IndexFunc(versions, func(v int64) bool { return slices.Contains(shown, v) }); i >= 0 {
		row.Shown = versions[i]
	}
	return row, nil
}
