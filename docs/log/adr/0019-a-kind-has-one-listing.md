# 19. A kind has one listing

**Status:** accepted · 2026-12-21 · target: partly built. Pages are cut from an order that leads with rank; the listing module is not built yet

## Context

Rank, place, the unranked order and the listed rule grew apart. The
visibility and listed rules lived in five copies across SQL, Go and the
site, and the copies disagreed: an owned album with `auto` visibility was
public, but the rank rule left it out.

`/public/items` cut its pages in SQL order, scored first and then by
playtime, and sorted by place only after the cut. With 100 rows a page, the
games list and the overview left out Puzzle Agent at place 5, and places 15
and 16. One kind showed three counts: 207 listed, 189 scored and 188
ranked. An unranked entry sat below every ranked one, whatever its
division, against [ADR 8](./0008-scoring.md).

## Decision

- A kind's **listing** is its listed items in one order, each with its
  **place**, 1 to N, where N is the count of listed items. One Go module,
  `internal/listing`, decides it. Nothing else decides what is listed or in
  what order.
- The listed rule is a pure function over plain rows and the kind's
  settings: visibility, status, scored or not, copies, release type, heard
  share, listens and plays. SQL only loads the rows.
- **Leading** is a choice in each kind's definition, and the listing is its
  one reader:
  - Games, movies and series are led by prestige: division, best first;
    then rank inside the division; then the unranked order inside the
    division. Entries with no prestige score come after every division, in
    the unranked order. A score on another axis does not move an entry.
  - Artists, albums and tracks are led by their unranked order alone,
    listening or plays. ap's prestige does not move them.
- Pages, counts, tier lists, the overview and the timeline read the
  listing. A page of items is cut from it, except for a kind with an overview
  sort: the site sorts its whole listing by that sort first and then cuts the
  page. A kind over 500 listed items keeps the listing order. The `#` cell shows the place for
  every kind, and "of N" counts listed items. Rank is an input to the order,
  and no page shows it.
- Inside every tier division, entries keep their listing order, except on
  an axis that reads a rating: there they follow the rating, best first,
  then the title. The overview takes the first entries of the listing,
  unless the kind has an overview sort set in admin.
- Every public response is built from listing entries, which only the
  listing module makes. An invariant test checks that every item a public
  response names is listed.
- Admin shows each entry's presence as the listing decides it: listed,
  shown but not listed, or hidden.

## Consequences

- The `tiered` reach of `/public/items` is gone. The tier view groups the
  listing by division.
- An owned `auto` album gets a place. An unranked `S` game stays in `S`.
- The admin presence badge changes when an edit is saved, not while it is
  typed.
- A new kind picks its listed rule and its leading in its definition. Its
  list, places, tiers, overview and badge follow from them.
