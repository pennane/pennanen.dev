# 13. The streaming history is plays before the hourly sync

**Status:** accepted · 2026-12-01

## Context

Spotify's API shows only the last 50 plays, so the hourly sync holds plays
from mid-November 2026 on. ap's **streaming history** export holds every
play since 2012: about 237k rows, many of them skips, across 16.7k tracks
counted the way Spotify counts. It is a 14 MB ZIP, over the 4.5 MB a
Vercel request may carry.

## Decision

- A row is a play when it is a track played 30 seconds or more, the cut
  Spotify uses for its own play counts. Shorter rows, episodes and
  audiobooks are dropped.
- Only plays before the oldest hourly play are imported. The hourly sync
  owns everything after, so nothing is matched or counted twice.
- History plays are `play` observations about the track, like the hourly
  ones, keyed `history-play:<ts>:<track id>`, with `msPlayed` beside the
  usual data. Re-importing is harmless.
- The admin page reads the export's JSON files in the browser and sends
  their rows in chunks; Go holds them until the `spotify-history` sync
  runs, which fetches every played track once, knows its album from it and
  writes the plays. Albums known this way stay simplified; nothing fetches
  them in full.

## Consequences

- Every track played 30 seconds since 2012 is logged and public, by
  ADR 12. The database grows by the plays, about 16.7k track claims and
  about 9k simplified album claims.
- Plays count 0.1 each toward an album's listening, so a history of
  148k plays now outweighs the top lists for most albums.
- Held rows live in memory: a restart before the sync runs loses them,
  and they are sent again.
