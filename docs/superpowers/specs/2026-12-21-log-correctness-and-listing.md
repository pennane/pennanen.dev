# Log: correctness, cuts and one listing

Date: 2026-12-21. Local file, not committed.
Decisions come from an architecture review and a grilling session.
Domain words: `docs/log/GLOSSARY.md`. Listing decision: `docs/log/adr/0019-a-kind-has-one-listing.md`.

## Why

Three audits of `apps/log` found:
- live defects that destroy takes, which ADR 6 calls irreplaceable;
- public leaks against ADR 10 and ADR 18;
- the visibility, listed and order rules in five copies that disagree, so list page 1 and the overview leave out Puzzle Agent (place 5) and places 15 and 16;
- dormant code and ADR claims that describe things never built.

The docs were already amended to match: ADR 3, 4, 6, 7, 8, 9, 10, 14, the glossary, and the new ADR 19. Each unbuilt decision is marked `target`.

## Order of work

1. Stop take loss (Q13.1 to Q13.4).
2. Fill history gaps (Q13.5).
3. Close the two quick public leaks (Q14.1, Q14.2).
4. Cut dormant code (Q16, Q17a).
5. The Listing module in Go (Q1 to Q12, Q14.3 to Q14.5).
6. The site moves to the new fields (Q10 step 2).
7. Go removes the old fields (Q10 step 3).
8. ADR lines name their tests (Q18).
9. Squash migrations (Q17).

## Decisions

### Takes are never lost (Q13)
1. Dismissing keeps the entry's scores and rank. Undismissing restores the item as it was. A dismissed item does not show, so pages and Rating comparisons leave it out.
2. Every foreign key from a take table to `item` or `entry` is `ON DELETE RESTRICT`. A fold moves the folded item's takes to the item that stays. A fold of an item whose entry ap logged by hand counts as written by ap. `DeleteItem` deletes takes explicitly.
3. A rekey that renames a claim writes an observation of the old body, as removing a claim does (ADR 4).
4. A kind move applies its ranking change on every path, the start rebuild included.
5. History plays fill gaps in the hourly plays. A history play is skipped when an hourly play of the same track ends within 30 seconds of it. 30 s is the shortest play that counts (ADR 13), so two real plays of one track cannot be closer.

### Public leaks (Q14)
1. `/public/items` without a known `kind` answers 400.
2. A public take is an allow-list: fields the kind declares for that take, not only-ap, not hidden by ap. No `fetchedAt`.
3. A part that is not listed, or is dismissed, has only its title and duration.
4. An item's play history counts listed tracks only.
5. Neighbours come with the item from Go. The sitemap pages through all listed items.

### The Listing module (Q1 to Q12, ADR 19)
- Package `internal/listing`. The enum `kind.Listing` becomes `kind.ListedWhen`.
- Interface for one kind: listed ids in order, `Place(id)` with N, `Has(id)`, presence (`listed`, `shown-not-listed`, `hidden`), and per listed item its reason (`by-rule`, `kept-by-ap`) and album facts.
- `MadeBy` stays outside: the caller intersects.
- SQL loads one plain row per entry of the kind, dismissed ones included. Pure Go decides presence, listed, order and place.
- Prestige-led kinds: division, rank inside it, unranked order inside it; no prestige score after every division. Other axes do not move entries. Music kinds: unranked order alone.
- N is the count of listed items. Pages are cut from the listing. Rank is not sent.
- Tiers group the listing by division on any axis, in listing order. The `tiered` reach goes.
- The overview takes the first listed entries unless the kind has an admin overview sort.
- The timeline ranks listed items that the listing says are heard-through albums (albums) or listed (artists). `timelineRanked` loses its SQL.
- The commit-counter cache stays and caches the listing.
- Public builders take `listing.Entry`, which only `internal/listing` makes. An invariant test checks every id in every public response is listed.
- Admin presence comes from Go. The site deletes `presenceOf`. The Editor badge changes on save.
- Wire change in three steps: Go adds `place` and `of`; the site switches; Go removes `rank` and `order`.

### Cuts (Q16, Q17a)
- `item_overlap`: replaced by one log line; table dropped.
- `POST`/`DELETE /admin/relations` and their store code. Existing `ap` link records are still read.
- `move-images`, Go `GET /images/{name}`, `DELETE /admin/items/{id}`, `POST /admin/backup`.
- `ListedPlaysCounted`, `PlaysCountedForListing`; `Kind.DefaultAxes` and `Kind.RankedAxis` become constants; the admin item filters `visibility`, `suggested`, `dismissal`, `tag`; the sync `onChange` hook and the notifier debounce.
- `import-sleeves`, `internal/sleeves`, `GET /admin/albums/owned`.
- `legacy_*` tables, after a check that the newest backup holds them.
- Kept on purpose: the `crowd` and `activity` axis sorts (Q17b).

### Docs stay true (Q18)
Every ADR decision line ends with the test that checks it, `(TestName)`, or with `target`. A Go test reads the ADRs and fails when a named test does not exist in `apps/log`.

### Migrations (Q17)
Migrations 0001 to 0026 become one baseline. A database already at version 26 skips the baseline. The old migration tests go.
