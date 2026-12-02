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
- A kind with plays can set **listed from** N plays. What has fewer stays
  public and keeps its page, but is left out of the kind's list and its
  count.
- An album's **tracks that count** are those of a minute or more whose
  title does not mark an extra version (a remix, mix, edit, demo, live,
  bonus or similar after " - " or in brackets), unless every one does.
- Spotify measures an album's **unheard tracks**: tracks that count neither
  played nor marked `listened` by ap, counted on the edition with the
  fewest. Only ap sees the count.
- Spotify measures an album's **back to back plays**: the fewest plays of
  any track that counts, on a fully heard edition, the best one. Tracks ap
  marked listened are left out of it. Album plays stay the sum of track plays.
- **Listed from** counts plays or back to back plays, as the kind chooses. A kind can name
  a measure that leaves its items out of the list while it is above zero;
  albums name unheard tracks, so a **partly heard** album is not listed.
- What ap scored or made public is always listed, whatever the floor or the
  unheard tracks.
- A kind's list has an **every** twin (`/log/<kind>/every`) holding all it
  shows, listed or not, with its own pages and tiers.
- An artist page keeps works off the list folded away behind a toggle by the heading; a
  track's albums show them all. Visibility `public` is how ap lists an album the rules leave out.
- Lists show 200 items a page; sorting works within a page. Tiers are not
  paged: they hold everything scored, or everything listed when a tier axis
  is read from a source.
- An artist page carries every public work with its play days; the site
  shows every listed one played in the chosen stretch of time, most played first.
- **Editions** of one release are one album: Spotify albums sharing a main
  artist, a release type and a title (case and spacing aside) settle onto one
  item through a `spotify-release` identity. Editions already logged apart
  fold into one; the one ap wrote on is kept, under the shorter slug. When ap
  wrote on more than one, they stay apart as an overlap. The album page
  lists the longest tracklist.
- Spotify's `available_markets` is dropped from every response before it is
  stored, and was stripped from stored claims (ADR 4).

## Consequences

- About 9,000 releases get fetched once, 1,000 an hour; stripping the
  markets more than pays for their size.
- An edition titled apart ("Deluxe Edition", "Remastered") is still its
  own album, and its tracks are their own recordings when their ISRCs differ.
- A folded edition's slug stops resolving.
- A track heard only from a compilation has no main release until its album
  is known.
