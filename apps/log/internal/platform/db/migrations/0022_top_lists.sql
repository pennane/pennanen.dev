CREATE TEMP TABLE top_list_place (
  signal       TEXT NOT NULL,
  about_source TEXT NOT NULL,
  time_range   TEXT NOT NULL,
  day          TEXT NOT NULL,
  place        INTEGER NOT NULL CHECK (place >= 1),
  entry        TEXT NOT NULL CHECK (json_valid(entry)),
  observed_at  TEXT NOT NULL,
  UNIQUE (signal, time_range, day, place),
  CHECK ((signal = 'top-track-list' AND about_source = 'spotify-album')
      OR (signal = 'top-artist-list' AND about_source = 'spotify-artist'))
);

INSERT INTO top_list_place (signal, about_source, time_range, day, place, entry, observed_at)
SELECT 'top-track-list',
       about_source,
       json_extract(data, '$.range'),
       json_extract(data, '$.day'),
       json_extract(data, '$.rank'),
       CASE WHEN json_extract(data, '$.trackId') IS NOT NULL
            THEN json_object('track', json_extract(data, '$.trackId'), 'album', about_external_id)
       END,
       observed_at
  FROM record_observation
 WHERE source = 'spotify' AND signal = 'top-track';

INSERT INTO top_list_place (signal, about_source, time_range, day, place, entry, observed_at)
SELECT 'top-artist-list',
       about_source,
       json_extract(data, '$.range'),
       json_extract(data, '$.day'),
       json_extract(data, '$.rank'),
       json_quote(about_external_id),
       observed_at
  FROM record_observation
 WHERE source = 'spotify' AND signal = 'top-artist';

CREATE TEMP TABLE top_artists_listed (
  time_range  TEXT NOT NULL,
  day         TEXT NOT NULL,
  artists     INTEGER NOT NULL,
  observed_at TEXT NOT NULL
);

INSERT INTO top_artists_listed (time_range, day, artists, observed_at)
SELECT json_extract(data, '$.range'),
       json_extract(data, '$.day'),
       json_extract(data, '$.count'),
       observed_at
  FROM record_observation
 WHERE source = 'spotify' AND signal = 'top-artists-listed';

CREATE TEMP TABLE top_list (
  signal      TEXT NOT NULL,
  time_range  TEXT NOT NULL,
  day         TEXT NOT NULL,
  observed_at TEXT NOT NULL,
  entries     TEXT NOT NULL CHECK (json_valid(entries)),
  PRIMARY KEY (signal, time_range, day)
);

CREATE TEMP TABLE top_list_length (
  signal      TEXT NOT NULL,
  time_range  TEXT NOT NULL,
  day         TEXT NOT NULL,
  places      INTEGER NOT NULL,
  observed_at TEXT NOT NULL,
  PRIMARY KEY (signal, time_range, day)
);

INSERT INTO top_list_length (signal, time_range, day, places, observed_at)
SELECT signal, time_range, day, max(place), min(observed_at)
  FROM top_list_place
 GROUP BY signal, time_range, day;

INSERT INTO top_list (signal, time_range, day, observed_at, entries)
WITH RECURSIVE place_number (place) AS (
  SELECT 1
  UNION ALL
  SELECT place + 1 FROM place_number WHERE place < (SELECT max(places) FROM top_list_length)
)
SELECT l.signal, l.time_range, l.day, l.observed_at, json_group_array(json(p.entry) ORDER BY n.place)
  FROM top_list_length l
  JOIN place_number n ON n.place <= l.places
  LEFT JOIN top_list_place p
    ON p.signal = l.signal AND p.time_range = l.time_range AND p.day = l.day AND p.place = n.place
 GROUP BY l.signal, l.time_range, l.day;

INSERT INTO top_list (signal, time_range, day, observed_at, entries)
SELECT 'top-artist-list', time_range, day, min(observed_at), '[]'
  FROM top_artists_listed
 WHERE artists = 0
 GROUP BY time_range, day;

INSERT INTO record_observation (about_source, about_external_id, source, signal, key, observed_at, data)
SELECT 'spotify',
       signal || ':' || time_range,
       'spotify',
       signal,
       signal || ':' || time_range || ':' || day,
       observed_at,
       json_object('range', time_range, 'day', day, 'depth', 'all', 'entries', json(entries))
  FROM (
    SELECT *, lag(entries) OVER (PARTITION BY signal, time_range ORDER BY day) AS entries_the_day_before
      FROM top_list
  )
 WHERE entries_the_day_before IS NULL OR entries_the_day_before <> entries;

INSERT INTO record_observation (about_source, about_external_id, source, signal, key, observed_at, data)
SELECT 'spotify',
       'top-lists-checked',
       'spotify',
       'top-lists-checked',
       'top-lists-checked:' || day,
       min(observed_at),
       json_object('day', day)
  FROM (
    SELECT day, observed_at FROM top_list_place
    UNION ALL
    SELECT day, observed_at FROM top_artists_listed
  )
 GROUP BY day;

CREATE TEMP TABLE play_on_an_album (
  about_source TEXT NOT NULL CHECK (about_source = 'spotify-album')
);

INSERT INTO play_on_an_album (about_source)
SELECT about_source FROM record_observation WHERE source = 'spotify' AND signal = 'play';

UPDATE record_observation
   SET about_source = 'spotify-track-id',
       about_external_id = json_extract(data, '$.trackId'),
       data = json_set(data, '$.albumId', about_external_id)
 WHERE source = 'spotify' AND signal = 'play' AND about_source = 'spotify-album';

DELETE FROM record_observation
 WHERE source = 'spotify' AND signal IN ('top-track', 'top-artist', 'top-artists-listed');

DROP TABLE play_on_an_album;
DROP TABLE top_list;
DROP TABLE top_list_length;
DROP TABLE top_artists_listed;
DROP TABLE top_list_place;
