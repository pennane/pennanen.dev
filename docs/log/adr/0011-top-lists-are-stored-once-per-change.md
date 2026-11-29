# 11. Top lists are stored once per change

**Status:** accepted · 2026-11-24

## Context

Spotify's top lists were fetched to the end every day: about 4090 long-term,
1580 medium and 250 short tracks, plus artists. Each track on each day became
its own row, about 6000 rows a day. Spotify refreshes the lists only every
few days, so most rows repeated the day before. Only the top of a list says
much about what ap listens to; the tail is mostly noise. Album pages already
list their tracks, but a track showed nothing about listening.

## Decision

- Top lists are fetched 100 deep. A **top list** is one observation about
  the Spotify account (`spotify:top-track-list:<range>`,
  `spotify:top-artist-list:<range>`), with key `<signal>:<range>:<day>` and
  data `{"range","day","depth","entries"}`. `depth` is `"top-100"` or
  `"all"`: lists recorded before 2026-11-25 were fetched to the end. Track
  entries are `{"track":<spotify id>,"album":<spotify id>}` in place order;
  artist entries are artist ids. Lists recorded before 2026-11-25 may hold
  `null` where the old rows had no entry for a place; readers skip nulls.
- A list is written only when its entries differ from the newest stored
  list of the same signal and range.
- **Top lists checked** is one observation per day the sync looked at the
  lists (`spotify:top-lists-checked`, key `top-lists-checked:<day>`). A list
  is current from its day until the next list of the same kind and range;
  its weight is the number of checked days it was current.
- Sums (listening, track rank) read places 1 to 100 of every list; N, the
  list's length, is capped at 100. Presence, such as an album being
  `listened`, reads every place.
- Plays are about the track (`spotify-track-id:<id>`), with `albumId` in
  their data.
- Tracks get `plays` and `all_time_rank` measures. Album pages show them per
  track.

## Consequences

- About 6000 rows a day become at most 7 rows a day.
- The listening of albums that lived in the deep tail drops to 0 until
  plays accrue; on 2026-11-24 that was 347 of 530 logged albums and
  artists. The streaming history export fills them back in with every play.
- The streaming history export lands as plays on tracks.
