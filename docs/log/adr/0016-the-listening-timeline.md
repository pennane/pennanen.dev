# 16. The listening timeline

**Status:** accepted · 2026-12-02

## Context

ap has plays from 2012. The album and artist lists show listening as it is
today, so eras, obsessions and what came back are lost. A bump chart of the
monthly top 10 shows them, but the site has no scores to rank by, and the
listening itself stays private (glossary "listening").

## Decision

- The timeline replays listening at the end of every month in UTC, with now
  as the last point. It reads the same weighted plays, half-lives and ties as
  the list score, so its last point orders the same as the list. An album's
  point is its full listens over its songs' decayed plays at that moment,
  and its plays in a month or year are the full listens of that stretch.
- An item ranks only when it shows on the list's every view. An album ranks
  only when it is an `album` heard through.
- Go sends ranks and plays per month and per year, and each item's title,
  slug and peak month. The listening never leaves Go.
- The timeline rides on the kind response, `GET /public/kinds/{kind}?with=timeline`,
  so it is cached with it. There is no new endpoint, table or job.
- A quiet month, under 30 plays of any kind, keeps the ranking of the month
  before it. The timeline starts at the first month that is not quiet, and
  the last point is never quiet.
- A year ranks by the average month-end listening over its months that are
  not quiet. A year with only quiet months has no ranking.

## Consequences

- Only kinds weighed by listening, album and artist, have a timeline and can
  default to the timeline view.
- The timeline is computed on each request that asks for it, from every play.
- Sparse months, mostly 2013 to 2017, read as flat lines instead of noise.
