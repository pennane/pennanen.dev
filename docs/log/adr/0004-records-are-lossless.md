# 4. Records are lossless

**Status:** accepted · 2026-11-15

## Context

Sources disagree, change their answers and forget. A re-sync must never
clobber ap's fixes, and the model must be free to change later, replaying
what sources once said. Some of it can never be fetched again: Spotify's top
lists only show today, and Letterboxd blocks paginated pages.

## Decision

- A **claim** is what one source says now about one thing, kept exactly as
  received. It is keyed by **identity**, `(source, external id)`, not by
  item. A re-sync replaces it wholesale; nothing edits it. The store sets
  its `changed_at` on put-claim, when the new reading differs from the
  stored one; re-reading at start never moves it.
- A source writes records in three ways only: put a claim, remove a claim,
  observe. Removing a claim leaves an observation of what it said, so
  nothing is lost.
- An **observation** is what a source said at one moment: _Pendulum in the
  4-week top 5 on 2026-03-14_. Appended, never changed or replaced.
- A **reading** is what a source's reader takes from a claim. It is stored
  beside the claim, written in the same transaction and tagged with the
  readers version; at start, claims with no reading or an older version
  are read again. Everything above records works from readings, never from
  claim bodies.
- ap's corrections to the world are records from the source `ap`: field
  overrides, items added by hand, **match answers**, **link edits** and
  merge answers, each with when ap made it. The world reads them like any
  other source's records. An **outside take**, ap's rating or
  review on another site, is a claim from that site's take source
  (`letterboxd-take`, `steam-take`), apart from what the site says about
  the thing.

## Consequences

- Data is stored redundantly on purpose. Changing a source ranking, a reader
  or the whole model needs no migration of records, only a rebuild.
- Records are never trimmed, with one exception: Spotify responses lose
  what nothing reads before they are stored. That is `available_markets`,
  the list of countries a release streams in, which was most of an album
  claim's size (ADR 14); `href`, `uri` and `external_urls`, which only
  restate the id, so the reader builds the link from it; and
  `preview_url`. They went at every depth, from stored claims too, and
  took the database from 438 to 300 MB. Records and takes are what the
  backup is for.
- Observations grow forever; one row per signal per day is small enough.
- A claim no reader can read is read again on every start.
