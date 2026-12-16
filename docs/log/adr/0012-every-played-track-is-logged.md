# 12. Every played track is logged

**Status:** accepted · 2026-11-29

## Context

Tracks existed only as rows on logged albums, from their tracklists. Plays
were stored for every track, but most played tracks had no item, and none
had a page. ap wants visitors to see how much and roughly when ap listened
to a track, without showing when exactly.

## Decision

- Plays fetch their tracks. A play about a Spotify track id the log doesn't
  know gets the track fetched, whatever album it is from.
- Every played track is logged `listened` from its first play, by the rule
  `spotify-track`. A dismissed track stays dismissed.
- A track links `by` its first artist and `with` the rest, as albums do,
  so artists can sum their tracks later.
- Public track and album pages carry a **play history**, read from the
  stored plays when the page is asked for. It holds days and months only:
  no time of day leaves Go. An entry's public `updatedAt` is a day too,
  since a track's entry is made within the hour of its first play.
- A track's page links the first public album it is part of; otherwise it
  names its album as text.
- The hourly plays sync asks Spotify only for tracks it newly saw played;
  the nightly sync asks again for every played track still unknown, and
  reports how many Spotify did not return as one problem.

## Consequences

- Every track ap plays is public. Dismissing a track keeps it off.
- An album's play history is its tracks' together; plays of a track count
  for every logged album it is on.
- The site turns the last played day into words like "last week" when it
  renders, so the words can be up to a week behind until the weekly
  refresh or a publish.
