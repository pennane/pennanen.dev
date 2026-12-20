# 17. Owned records are shown

**Status:** accepted · 2026-12-19

## Context

A record ap owns matters, whether or not it was ever played. Discogs holds
ap's collection and is the truth about what is owned. The Spotify lists show
only what ap heard, so a shelf of records would stay out of the log.

## Decision

- A Discogs release is a **pressing**: an identity of an album, matched onto
  the album by artist and title. A copy ap owns is a take on that album,
  written from outside the log by the daily Discogs sync.
- Matches cross scripts: a release titled "Funky Stuff = ファンキー・スタッフ"
  matches on its whole title, else on any of its parallel titles, and an
  artist whose name finds nothing matches on its Discogs name variations
  written in another script, looked up once per artist, when together they
  find exactly one artist. Only Latin letters lose their accents.
- Go measures **copies** on an album, one per copy, and on an artist, the sum
  of its albums' copies. An item with `copies` of 1 or more is shown under
  visibility `auto` and is listed, whatever its status, heard share or band.
  Visibility `private` still hides it.
- Owning an album logs the album and its artist, untriaged, and nothing else.
- A copy gone from Discogs is gone from the log. The entry stays, with no
  copies, and is hidden again unless something else shows it.
- Only ap's own photos spin. A Discogs cover is a still cover, used only for
  albums that exist only on Discogs. Discogs' API terms forbid keeping its
  images, so a Discogs cover is linked from Discogs, never downloaded or
  stored: the release claim holds the cover's Discogs URL and the browser
  loads it from Discogs. Images ap stores never go through Vercel.
- The public album carries its pressings: link, format, label, catalogue
  number, pressing year, when the copy joined the collection and its Discogs
  folder. The month ap catalogued the collection (2021-05) is not shown as a
  date. The album page shows each copy's folder name, Uncategorized left out.
  Folders never decide anything.

## Consequences

- A Discogs-only album folds into the Spotify album when one appears.
- A match between a pressing and an album that the rules miss is made by
  hand, once per album and source.
- The item endpoint carries pressings, lists do not.
