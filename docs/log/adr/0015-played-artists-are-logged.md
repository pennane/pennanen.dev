# 15. Played artists are logged

**Status:** accepted · 2026-12-02

## Context

An artist was logged only from the top lists or behind a saved album, to
keep the artist list short. The streaming history (ADR 13) brought 147k
plays from before the top lists were kept, and none of them reached an
artist: 4,183 artists with plays had no entry, holding a third of all plays.
$uicideboy$, the most played artist, had no page. Tracks (ADR 12) and
albums (ADR 14) are logged from plays; artists were the gap. **Listed from**
(ADR 14) now keeps a list short without keeping items off the log.

## Decision

- Every artist credited on a played track, `by` or `with`, is logged
  `listened` by the rule `spotify-artist` from the first play of their
  tracks. Spotify's "Various Artists" never is. The top lists still decide
  when an artist is `listening`.
- Artists measure `plays`: the plays of the tracks they are `by`. A `with`
  credit logs the artist but adds no plays, so a featured singer does not
  rank on the lead artist's plays. A play of a track with two `by` artists
  counts once for each.
- The daily sync fetches every credited artist the log doesn't know yet.
- Tracklists fill in the nightly sync only. The hourly plays sync filled
  them too while about 9,000 releases waited; once they were in, checking
  every album's claim each hour read 35 MB of JSON on a box that can't
  cache it, and stalled the API for 30 s at a time.

## Consequences

- About 6,600 artists are logged, most with a handful of plays. Artists can
  be listed from N plays to keep the list to the ones ap listens to.
- About 2,100 artists heard only as features are fetched once, and get
  pages.
- A track with many artists logs them all. Dismissing one keeps it off.
