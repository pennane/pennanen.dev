# 14. Played albums are logged

**Status:** accepted · 2026-12-02

## Context

An album was logged only when ap saved it, and only logged albums got their
tracklists. Most played tracks therefore had no album to link to, and the
album list held 179 of the thousands of albums ap had played. Logging every
played release would bury the list in singles, compilations and albums
heard once.

## Decision

- Every release with a played track gets its tracklist, except
  compilations. Only the album is fetched, never its unplayed tracks: an
  album page lists those from the tracklist, greyed and without a page.
- A track's **main release** is the best kind of release it is on: an
  album, else a single. Compilations never are.
- Every main release of a played track is logged `listened`, by the rule
  `spotify-album`, from the first play of its tracks. Saved albums are
  logged as before, compilations included.
- A track's page links its best public release: album, then single, then
  compilation.
- Tracks can set **listed from** N plays. What has fewer stays public and
  keeps its page, but is left out of the track list and its count. Albums
  and artists have no such floor.
- An album's **tracks that count** are those of a minute or more whose
  title does not mark an extra version (a remix, mix, edit, demo, live,
  bonus or similar after " - " or in brackets), unless every one does.
- Spotify measures an album's **heard share**: the part of the tracks that
  count that ap heard, in thousandths, on its best edition. Only ap sees it.
  A track is heard by a play of the same song on any edition of the album:
  titles are compared apart from case and edition marks, so a play of
  "Battery - Remastered" hears "Battery".
- Spotify measures an album's **back to back plays**: the fewest plays of
  any track that counts, on an edition heard through, the best one. Tracks ap
  marked listened are left out of it. Album plays stay the sum of track plays.
- An album is listed when its release type is album, it is **heard
  through** (a heard share of 80% or more) and its band is not noise.
  Singles and compilations stay on the every list.
- An artist is listed when its band is not noise.
- What ap scored or made public is always listed, whatever the floor, the
  release type, the heard share or the band.
  An album or artist ap owns a copy of is listed too (ADR 17).
- A kind's list has an **every** twin (`/log/<kind>/every`) holding all it
  shows, listed or not, with its own pages and tiers.
- An artist page keeps works off the list folded away behind a toggle by the heading; a
  track's albums show them all. Visibility `public` is how ap lists an album the rules leave out.
- Lists show 200 items a page; search, filters and sorts reach every page,
  and a music list's `#` is its place in the whole list being read. Tiers
  are not paged: they hold everything scored, or everything listed when a
  tier axis is read from a source.
- An artist page carries every public work with its play days; the site
  shows every listed one played in the chosen stretch of time, most played first.
- **Editions** of one release are one album: Spotify albums sharing a main
  artist, a release type and a title settle onto one item through a
  `spotify-release` identity. Titles are compared apart from case, spacing
  and trailing **edition marks**: a trailing `(…)`, `[…]` or ` - …` that
  mentions remaster, deluxe, edition, expanded, anniversary, bonus or
  version, and none of remix, live, soundtrack, broadway, cast,
  international, acoustic, instrumental, demo, orchestral, a cappella,
  karaoke, session, commentary or Taylor's.
  Marks are dropped one after another, so "In Utero - 20th Anniversary -
  Deluxe Edition" is "In Utero". The album is titled without its marks.
  Discogs matches albums on the same title. Editions already logged apart
  fold into one; the one ap wrote on is kept, under the shorter slug. When
  ap wrote on more than one, they stay apart as an overlap. Full listens are
  the plays that 80% of an edition's songs reach, a song's plays counted
  across every edition, and the album takes its best edition's. The album page
  shows one tracklist per edition, as tabs in release order titled with the
  edition and its track count, each with its year and Spotify link. The tab
  shown first is the edition with the most plays; with none, the earliest,
  then the shortest.
- Spotify's `available_markets` is dropped from every response before it is
  stored, and was stripped from stored claims, with the other fields
  nothing reads (ADR 4).

## Consequences

- About 9,000 releases get fetched once, 1,000 a sync; stripping the
  markets more than pays for their size.
- An edition titled apart only by edition marks ("Deluxe Edition",
  "Remastered"), case, punctuation or accents ("leaving meaning." and
  "Leaving Meaning", a re-upload Spotify no longer shows in search) is one
  album with the rest; its tracks are still their own
  recordings when their ISRCs differ. A remix, live, soundtrack, cast,
  international, acoustic, instrumental, demo or re-recorded ("Taylor's
  Version") release keeps its own album, as does any other bracket.
- A folded edition's slug stops resolving, with no redirect.
- Wine vintages are expected to follow the same pattern later: one item,
  its vintages listed on its page.
- A track heard only from a compilation has no main release until its album
  is known.
