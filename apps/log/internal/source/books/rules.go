package books

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/rule"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

const RuleAuthorsBooks = "authors-books"

var (
	ShelfProposer  = rule.Proposer{Source: "book-shelves", Propose: proposeFromShelves}
	AuthorProposer = rule.Proposer{Source: "book-authors", Follows: kind.Book, Propose: proposeFromBooks}
)

var statusOfShelf = map[reading.Shelf]string{
	reading.ShelfWant:    kind.Want,
	reading.ShelfReading: kind.Reading,
	reading.ShelfRead:    kind.Read,
	reading.ShelfDropped: kind.Dropped,
}

type shelvedOnASite struct {
	itemID     int64
	site       string
	Shelf      reading.Shelf `json:"shelf"`
	ShelfSince string        `json:"shelf_since"`
}

type bookOnSite struct {
	itemID int64
	site   string
}

func proposeFromShelves(ctx context.Context, q record.Queryer) ([]rule.Proposal, error) {
	shelved, err := takesOfBooks(ctx, q)
	if err != nil {
		return nil, err
	}
	newest := map[bookOnSite]int{}
	for i, take := range shelved {
		on := bookOnSite{take.itemID, take.site}
		if best, seen := newest[on]; !seen || rule.Normalized(take.ShelfSince) > rule.Normalized(shelved[best].ShelfSince) {
			newest[on] = i
		}
	}
	proposals := []rule.Proposal{}
	for i, take := range shelved {
		if newest[bookOnSite{take.itemID, take.site}] != i {
			continue
		}
		proposals = append(proposals, logged(take.itemID, take.site))
		if status, says := statusOfShelf[take.Shelf]; says {
			proposals = append(proposals, saysStatus(take.itemID, take.site, status, take.ShelfSince))
		}
	}
	return proposals, nil
}

func logged(itemID int64, by string) rule.Proposal {
	return rule.Proposal{ItemID: itemID, Rule: by, Subject: rule.SubjectEntry, Value: rule.EntryLogged, Strength: rule.Applying}
}

func saysStatus(itemID int64, by, status, since string) rule.Proposal {
	return rule.Proposal{ItemID: itemID, Rule: by, Subject: rule.SubjectStatus, Value: status, Strength: rule.Applying, ChangedAt: since}
}

func takesOfBooks(ctx context.Context, q record.Queryer) ([]shelvedOnASite, error) {
	book, _ := kind.Get(kind.Book)
	args := []any{kind.Book}
	for _, take := range book.Takes {
		args = append(args, take.Source)
	}
	rows, err := q.QueryContext(ctx, `
		SELECT i.id, r.external_id, r.reading FROM record_reading r
		JOIN item_identity t ON t.source = r.source AND t.external_id = r.external_id
		JOIN item i ON i.id = t.item_id AND i.kind = ?
		WHERE r.source IN (?`+strings.Repeat(", ?", len(book.Takes)-1)+`)
		ORDER BY i.id, r.external_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	shelved := []shelvedOnASite{}
	for rows.Next() {
		var take shelvedOnASite
		var rowKey, stored string
		if err := rows.Scan(&take.itemID, &rowKey, &stored); err != nil {
			return nil, err
		}
		row, err := record.ParseIdentity(rowKey)
		if err != nil {
			return nil, err
		}
		take.site = row.Source
		if err := json.Unmarshal([]byte(stored), &take); err != nil {
			return nil, fmt.Errorf("the take of %s: %w", row, err)
		}
		shelved = append(shelved, take)
	}
	return shelved, rows.Err()
}

type bookStanding int

const (
	noneTriaged bookStanding = iota
	oneWanted
	oneRead
	oneBeingRead
)

var standingOfBook = map[string]bookStanding{
	kind.Want:    oneWanted,
	kind.Read:    oneRead,
	kind.Dropped: oneRead,
	kind.Reading: oneBeingRead,
}

var statusOfAuthor = map[bookStanding]string{
	oneWanted:    kind.Want,
	oneRead:      kind.Read,
	oneBeingRead: kind.Reading,
}

type authorsBooks struct {
	authorID int64
	standing bookStanding
	since    string
}

func proposeFromBooks(ctx context.Context, q record.Queryer) ([]rule.Proposal, error) {
	authors, err := authorsOfShownBooks(ctx, q)
	if err != nil {
		return nil, err
	}
	proposals := []rule.Proposal{}
	for _, author := range authors {
		proposals = append(proposals, logged(author.authorID, RuleAuthorsBooks))
		if status, says := statusOfAuthor[author.standing]; says {
			proposals = append(proposals, saysStatus(author.authorID, RuleAuthorsBooks, status, author.since))
		}
	}
	return proposals, nil
}

func authorsOfShownBooks(ctx context.Context, q record.Queryer) ([]authorsBooks, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT a.id, st.status, coalesce(st.decided_at, '') FROM relation r
		JOIN item a ON a.id = r.to_id AND a.kind = ?
		JOIN item b ON b.id = r.from_id AND b.kind = ?
		JOIN shown_entry e ON e.item_id = b.id
		JOIN entry_status st ON st.item_id = b.id
		WHERE r.type IN (?, ?)
		ORDER BY a.id, b.id`, kind.Author, kind.Book, kind.LinkBy, kind.LinkWith)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	authors := []authorsBooks{}
	for rows.Next() {
		var authorID int64
		var status, decidedAt string
		if err := rows.Scan(&authorID, &status, &decidedAt); err != nil {
			return nil, err
		}
		if len(authors) == 0 || authors[len(authors)-1].authorID != authorID {
			authors = append(authors, authorsBooks{authorID: authorID})
		}
		authors[len(authors)-1].follow(standingOfBook[status], decidedAt)
	}
	return authors, rows.Err()
}

func (a *authorsBooks) follow(book bookStanding, decidedAt string) {
	switch {
	case book > a.standing:
		a.standing, a.since = book, decidedAt
	case book == a.standing:
		a.since = max(a.since, decidedAt)
	}
}
