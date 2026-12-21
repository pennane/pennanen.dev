CREATE TABLE timeline_month (
  kind      TEXT NOT NULL,
  at        TEXT NOT NULL,
  quietness TEXT NOT NULL,
  scored    TEXT NOT NULL,
  PRIMARY KEY (kind, at)
);

CREATE TABLE timeline_year (
  kind   TEXT NOT NULL,
  year   TEXT NOT NULL,
  scored TEXT NOT NULL,
  PRIMARY KEY (kind, year)
);

CREATE TABLE timeline_peak (
  kind    TEXT NOT NULL,
  item_id INTEGER NOT NULL REFERENCES item(id) ON DELETE CASCADE,
  at      TEXT NOT NULL,
  PRIMARY KEY (kind, item_id)
);
