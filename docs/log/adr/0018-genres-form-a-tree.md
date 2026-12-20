# 18. Genres form a tree

**Status:** accepted · 2026-12-20

## Context

Spotify tags artists with free-form genres. ap's listed artists carry about
470 of them, from "rock" to "finnish melodic death metal". Fixed buckets
like Discogs' 15 genres are too coarse; the raw tags split hairs. No
published taxonomy places Spotify's tags.

## Decision

- A genre's **parent** is the longest ending of its name that is itself a
  genre someone is tagged with: "finnish pop" sits under "pop", "west coast
  hip hop" under "hip hop". "music" is never a parent.
- Where endings miss, a **parent link** written in Go places the genre:
  bebop under jazz, house under electronic, disco under funk. Links are data
  in `world/genre`; a wrong placement is a one-line change.
- Tags are used as Spotify writes them. Place and era words ("finnish",
  "classic") are not stripped: "finnish pop" is a genre of its own, under pop.
- A genre's share is the plays of the listed artists in it or under it, out
  of the plays of every listed artist with a genre. An artist counts once
  per genre, however many of its tags fall under it.
- A genre's **itself** is the artists tagged with it and with none of its
  subgenres: "rock (other)".
- Genres and itselfs under 1% of plays are left out.
- The tree rides on the artist kind response, `GET /public/kinds/artist?with=genres`,
  with each genre's five most played artists by title and slug. Plays per
  artist stay in Go. There is no new endpoint, table or job.
- The site shows it as a band that opens into a genre, without animation.
  The open genre is a query parameter, `?view=genres&genre=finnish+pop`,
  pushed by the page so back and forward step through genres; its path
  comes from the tree. Genres open from buttons, not links, so they add no
  crawlable pages and no server renders.

## Consequences

- Only artists have genres to show; albums would repeat their artists'.
- The tree is computed on each request that asks for it.
- A genre Spotify drops leaves the tree with the next sync; a link to it
  does nothing.
