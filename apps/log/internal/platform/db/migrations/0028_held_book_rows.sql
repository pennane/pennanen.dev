CREATE TABLE held_book_row (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  row_source TEXT NOT NULL,
  data       TEXT NOT NULL CHECK (json_valid(data)),
  reason     TEXT NOT NULL CHECK (reason IN ('probable-swap', 'fits-several')),
  held_on    TEXT NOT NULL
);

CREATE TABLE held_book_row_candidate (
  held_row_id INTEGER NOT NULL REFERENCES held_book_row (id) ON DELETE CASCADE,
  item_id     INTEGER NOT NULL REFERENCES item (id) ON DELETE CASCADE,
  PRIMARY KEY (held_row_id, item_id)
);

CREATE INDEX held_book_row_candidate_item ON held_book_row_candidate (item_id);
