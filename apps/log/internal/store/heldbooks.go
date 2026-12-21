package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

type HeldReason string

const (
	ProbableSwap HeldReason = "probable-swap"
	FitsSeveral  HeldReason = "fits-several"
)

type HeldRow struct {
	ID         int64
	RowSource  string
	Row        json.RawMessage
	Reason     HeldReason
	Candidates []int64
}

func (s *Store) ReplaceHeldRows(ctx context.Context, rowSource string, rows []HeldRow) error {
	return s.WriteBooks(ctx, func(w *BookWriter) error { return w.ReplaceHeldRows(ctx, rowSource, rows) })
}

func (s *Store) HeldRows(ctx context.Context) ([]HeldRow, error) {
	return heldRowsWhere(ctx, s.db, "")
}

func (s *Store) HeldRow(ctx context.Context, id int64) (HeldRow, error) {
	held, err := heldRowsWhere(ctx, s.db, ` WHERE h.id = ?`, id)
	if err != nil {
		return HeldRow{}, err
	}
	if len(held) == 0 {
		return HeldRow{}, fmt.Errorf("%w: held row %d", ErrNotFound, id)
	}
	return held[0], nil
}

func (w *BookWriter) RemoveHeldRow(ctx context.Context, id int64) error {
	result, err := w.tx.ExecContext(ctx, `DELETE FROM held_book_row WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if removed, err := result.RowsAffected(); err != nil || removed == 0 {
		return errors.Join(err, fmt.Errorf("%w: held row %d", ErrNotFound, id))
	}
	return nil
}

func (w *BookWriter) ReplaceHeldRows(ctx context.Context, rowSource string, rows []HeldRow) error {
	held, err := heldRowsWhere(ctx, w.tx, ` WHERE h.row_source = ?`, rowSource)
	if err != nil || slices.Equal(contentsInOrder(held), contentsInOrder(rows)) {
		return err
	}
	if _, err := w.tx.ExecContext(ctx, `DELETE FROM held_book_row WHERE row_source = ?`, rowSource); err != nil {
		return err
	}
	for _, row := range rows {
		if err := holdRow(ctx, w.tx, rowSource, row); err != nil {
			return err
		}
	}
	return nil
}

func contentsInOrder(rows []HeldRow) []string {
	contents := make([]string, len(rows))
	for i, row := range rows {
		contents[i] = fmt.Sprint(row.Reason, slices.Sorted(slices.Values(row.Candidates)), string(row.Row))
	}
	slices.Sort(contents)
	return contents
}

func holdRow(ctx context.Context, tx *sql.Tx, rowSource string, row HeldRow) error {
	result, err := tx.ExecContext(ctx, `INSERT INTO held_book_row (row_source, data, reason) VALUES (?, ?, ?)`, rowSource, string(row.Row), row.Reason)
	if err != nil {
		return err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return err
	}
	for _, itemID := range row.Candidates {
		if _, err := tx.ExecContext(ctx, `INSERT INTO held_book_row_candidate (held_row_id, item_id) VALUES (?, ?)`, id, itemID); err != nil {
			return err
		}
	}
	return nil
}

func heldRowsWhere(ctx context.Context, q queryer, where string, args ...any) ([]HeldRow, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT h.id, h.row_source, h.data, h.reason, c.item_id FROM held_book_row h
		LEFT JOIN held_book_row_candidate c ON c.held_row_id = h.id`+where+`
		ORDER BY h.id, c.item_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	held := []HeldRow{}
	for rows.Next() {
		row := HeldRow{Candidates: []int64{}}
		var data string
		var candidate sql.NullInt64
		if err := rows.Scan(&row.ID, &row.RowSource, &data, &row.Reason, &candidate); err != nil {
			return nil, err
		}
		if len(held) == 0 || held[len(held)-1].ID != row.ID {
			row.Row = json.RawMessage(data)
			held = append(held, row)
		}
		if candidate.Valid {
			last := &held[len(held)-1]
			last.Candidates = append(last.Candidates, candidate.Int64)
		}
	}
	return held, rows.Err()
}
