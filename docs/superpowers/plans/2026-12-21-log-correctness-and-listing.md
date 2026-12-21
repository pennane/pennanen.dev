# Log correctness, cuts and one listing: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Stop take loss and public leaks in the log, cut dormant code, and replace five copies of the listed and order rules with one Listing module.

**Architecture:** Fixes land first, each as a small stage with a failing test. Then `internal/listing` becomes the only module that decides what is listed, in what order and at what place. Every public builder takes a `listing.Entry` that only that package can make. The site and Go change their wire shape in three steps, so no deploy order can break a page rebuild.

**Tech Stack:** Go 1.27, `modernc.org/sqlite`, `net/http`; Next.js site with zod schemas, TypeScript, oxlint.

**Spec:** `docs/superpowers/specs/2026-12-21-log-correctness-and-listing.md`. Also read `docs/log/adr/0019-a-kind-has-one-listing.md` and `docs/log/GLOSSARY.md`.

## Global Constraints

- No code comments of any kind, Go, TS or SQL (repo `CLAUDE.md`). Say it with names.
- Avoid booleans and impossible states: prefer enums and data shapes that cannot be wrong (repo `CLAUDE.md`).
- Use the glossary's words in code: listing, place, leading, fold, presence, take.
- No em dashes in any text a human reads, strings and docs included.
- Go tests are named as sentences (`TestDismissingKeepsScores`). Run Go tests with `cd apps/log && go test ./...`.
- The site has no test runner. Check the site with `pnpm --filter site lint` and `pnpm --filter site exec tsc --noEmit`.
- Commit messages follow the repo style: `log: <what is now true>` or `site: <what is now true>`, ending with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Do not push. The owner pushes.
- Work goes straight to `main`, with no pull requests. Each `## Stage` heading below is one stage: a run of commits that leaves `main` deployable and the live site working. Do not start a stage before the one it depends on is deployed.
- Go (VPS) and the site (Vercel) deploy separately. Each stage's **Ships** line gives the deploy order. When a stage changes both, the side that ships first goes in its own first commit, so the owner can deploy it alone.
- Go's request decoder rejects unknown fields (`api.go:394`). Before Go stops reading a field, the site stops sending it. Before Go stops sending a field, the site stops requiring it.
- A change to a reader needs `ReadersVersion` bumped, and a change to a derive needs `DeriveVersion` bumped.

## Review Focus

1. A kind with no listed items: the list, the overview and the tier view show nothing, and N is 0, with no error. Test in Task 13.
2. A `private` item that ap scored or owns: `private` wins, so the item is hidden and has no place. Test in Task 13.
3. Equal unranked values across a page boundary: the order breaks ties by item id, so page 1 and page 2 never repeat or skip an item. Test in Task 12.
4. A dismissed item keeps its score and position, but it takes no rank number. A later undismiss gives the same order as before. Test in Task 1.
5. A fold where both items have an entry and neither has words: the kept item's entry stays, and the folded entry's `logged_by` and timestamps do not overwrite it. Test in Task 2.

---

## Stage 1: takes are never lost

**Ships:** Go only. Depends on nothing.

### Task 1: Dismissal keeps scores and rank

**Files:**
- Modify: `apps/log/internal/store/entries.go` (`changeDismissal`)
- Modify: `apps/log/internal/store/ranks.go` (`ranksOf`)
- Test: `apps/log/internal/store/decisions_test.go`

**Interfaces:**
- Produces: `ranksOf` gives rank numbers only to entries in `shown_entry`. Stored `score` rows of dismissed items stay.

- [ ] **Step 1: Change `TestDismissingKeepsTheEntryButHidesIt`** so it asserts the scores stay: after dismissal, `len(view.Entry.Scores) == 1` and the prestige division is unchanged.
- [ ] **Step 2: Add `TestUndismissingRestoresTheRank`.** Three games ranked 1, 2, 3 in `S`. Dismiss rank 2: ranks of the others are 1 and 2. Undismiss: ranks are 1, 2, 3 in the first order.
- [ ] **Step 3: Run** `go test ./internal/store -run 'Dismiss'`. Expected: both fail.
- [ ] **Step 4: Remove the `clearScores` call from `changeDismissal`.** In `ranksOf`, join `shown_entry` so dismissed items get no rank number.
- [ ] **Step 5: Run** `go test ./...`. Expected: PASS.
- [ ] **Step 6: Commit** `log: dismissing keeps the scores and rank, so undoing it loses nothing`.

### Task 2: No fold or delete can remove a take

**Files:**
- Create: `apps/log/internal/platform/db/migrations/0027_takes_are_restricted.sql`
- Modify: `apps/log/internal/world/items.go` (`authorshipOf`, `fold`)
- Modify: `apps/log/internal/store/items.go:381` (`DeleteItem`)
- Test: `apps/log/internal/world/editions_test.go`, `apps/log/internal/store/decisions_test.go`

**Interfaces:**
- Produces: the take tables `entry`, `score`, `number_score_archive`, `status_choice`, `tag_choice`, `dismissal`, `take_field_shown` reference `item` or `entry` with `ON DELETE RESTRICT`. Derived tables (`proposal`, `measure`, `item_verdict`, `item_identity`) keep `CASCADE`.

- [ ] **Step 1: Add `TestAnEntryApLoggedByHandIsNeverFoldedAway`.** Edition B has an entry with `logged_by = 'ap'` and no words. A derive groups B with A (lower id). Expect B to be kept as written by ap, so the editions stay apart, and B's entry exists.
- [ ] **Step 2: Add `TestDeletingAnItemWithATakeTheDeleteDoesNotKnowFails`.** Insert a row into a test-only take table that references `item` with `RESTRICT`. Expect `DeleteItem` to return an error and the item to exist.
- [ ] **Step 3: Add `TestAFoldKeepsTheKeptEntry`** (Review Focus 5). A and B both have rule-logged entries with no words. After the fold, A's entry has A's `logged_by` and `created_at`.
- [ ] **Step 4: Run** `go test ./internal/world ./internal/store`. Expected: all three fail.
- [ ] **Step 5: Write migration 0027.** Rebuild each take table with `RESTRICT`, using the SQLite 12-step table rebuild (`PRAGMA foreign_keys=OFF`, create new, copy, drop, rename, `PRAGMA foreign_key_check`). Recreate the views that depend on them (`status_word`, `tag_word`, `entry_tag`, `shown_entry`, `entry_status`) unchanged.
- [ ] **Step 6: Change `authorshipOf`** so an entry with `logged_by = 'ap'` counts as written by ap. In `fold`, delete the folded item's rule-logged bare entry and its `proposal` and `measure` rows before `DELETE FROM item`. Any other take row makes the delete fail, and the fold returns that error.
- [ ] **Step 7: Change `DeleteItem`** to delete the item's take rows explicitly, then the item, in one transaction.
- [ ] **Step 8: Run** `go test ./...`. Expected: PASS, the migration tests included.
- [ ] **Step 9: Commit** `log: no fold or delete removes a take without saying so`.

### Task 3: A rekey keeps the old claim body

**Files:**
- Modify: `apps/log/internal/record/record.go:247` (`Rename`)
- Test: `apps/log/internal/record/record_test.go`

**Interfaces:**
- Consumes: the observation that `removeClaimAt` writes when it removes a claim.
- Produces: `Rename` writes that same observation for `from` before it deletes the claim.

- [ ] **Step 1: Add `TestRenamingAClaimLeavesAnObservationOfTheOldBody`.** Put a claim, rename it with new data. Expect one observation about `from` that holds the old data.
- [ ] **Step 2: Run** `go test ./internal/record -run Renaming`. Expected: FAIL.
- [ ] **Step 3: In `Rename`, call `removeClaimAt` for `from`** in place of the bare `DELETE`, then insert the claim under `to`.
- [ ] **Step 4: Run** `go test ./...`. Expected: PASS.
- [ ] **Step 5: Commit** `log: a rekey keeps what the claim said before`.

### Task 4: A kind move fixes the ranking on every path

**Files:**
- Modify: `apps/log/internal/store/readings.go` (`RereadClaims`)
- Modify: `apps/log/internal/store/records.go:195-219` (`settle`, `applyMove`)
- Modify: `apps/log/internal/world/rebuild.go` (`RebuildIfStale`)
- Test: `apps/log/internal/store/rekey_test.go`

**Interfaces:**
- Produces: `func (w *World) RebuildIfStaleWithin(ctx context.Context, tx *sql.Tx) (Report, error)`. `Store.RereadClaims` calls it inside its own transaction and runs `applyMove` for every `Report.Moves` entry before commit.

- [ ] **Step 1: Add `TestAKindMoveAtStartRanksTheItemAtTheBottom`.** A ranked film at position 0 in `S`, and a series at position 0 in `S`. Bump the derive so the film's readings make it a series, then call `RereadClaims`. Expect the series ranks to be 1 and 2, with the moved item last, and no two items with the same position.
- [ ] **Step 2: Run** `go test ./internal/store -run KindMoveAtStart`. Expected: FAIL.
- [ ] **Step 3: Add `RebuildIfStaleWithin`.** Make `RereadClaims` apply the moves through the same `applyMove` that `settle` uses.
- [ ] **Step 4: Run** `go test ./...`. Expected: PASS.
- [ ] **Step 5: Commit** `log: a kind move at start ranks the item like any other move`.

## Stage 2: history plays fill gaps

**Ships:** Go only. Depends on nothing.

### Task 5: History plays dedupe against hourly plays

**Files:**
- Modify: `apps/log/internal/source/spotify/history.go` (`beforeTheHourlySync` becomes `notHeardHourly`)
- Modify: `apps/log/internal/store/observations.go`
- Test: `apps/log/internal/source/spotify/history_test.go`

**Interfaces:**
- Produces: `const samePlayWithin = 30 * time.Second`. `func (s *Store) HourlyPlayNear(ctx context.Context, trackID string, at time.Time, within time.Duration) (bool, error)`.

- [ ] **Step 1: Replace `TestHistoryStopsWhereTheHourlySyncBegan` with `TestHistoryFillsAGapInTheHourlyPlays`.** Hourly plays on day 1 and day 3. History holds plays on days 1, 2 and 3; the day-1 and day-3 history plays end 2 s after their hourly twins. Expect exactly one new play: day 2.
- [ ] **Step 2: Add `TestTwoRealPlaysThirtySecondsApartAreBothKept`.** History holds two plays of one track 30 s apart and no hourly play. Expect both.
- [ ] **Step 3: Run** `go test ./internal/source/spotify -run History`. Expected: the gap test fails.
- [ ] **Step 4: Implement `HourlyPlayNear`** over keys with prefix `play:`, comparing `observed_at` with `at`, and skip a history play when it returns true.
- [ ] **Step 5: Run** `go test ./...`. Expected: PASS.
- [ ] **Step 6: Update the streaming-history bullet in `docs/log/GLOSSARY.md` and the decision in ADR 13:** history plays fill gaps, skipped when an hourly play of the same track ends within 30 s.
- [ ] **Step 7: Commit** `log: the streaming history fills gaps in the hourly plays`.

## Stage 3: two public leaks

**Ships:** site first, then Go. The site commit of Task 7 deploys before the Go commits. Task 6 is safe in any order, because the site always sends `kind`.

### Task 6: `/public/items` needs a known kind

**Files:**
- Modify: `apps/log/internal/api/public.go` (`publicItems`)
- Test: `apps/log/internal/api/api_test.go`

- [ ] **Step 1: Add `TestPublicItemsWithoutAKnownKindAreRefused`.** `GET /public/items?limit=5` and `?kind=nope&limit=5` both answer 400. Change the existing kindless call at `api_test.go:167` to pass `kind=game`.
- [ ] **Step 2: Run, expect FAIL. Make `publicItems` answer 400 unless `kind.Get` finds the kind. Run `go test ./...`, expect PASS.**
- [ ] **Step 3: Commit** `log: public items are asked for one kind at a time`.

### Task 7: A public take is an allow-list

**Files:**
- Modify: `apps/log/internal/world/kind/kind.go` (`Take`)
- Modify: `apps/log/internal/store/takes.go` (`TakeView.Public`)
- Modify: `apps/log/internal/api/public.go` (public take type)
- Test: `apps/log/internal/api/api_test.go`

**Interfaces:**
- Produces: `type PublicTake struct { Source string; Values map[string]any }` with JSON keys `source`, `values`. `func (t TakeView) Public(k kind.Take) PublicTake` keeps a value only when `k` declares the field, it is not `OnlyAP`, and ap did not hide it.

- [ ] **Step 1: Remove `fetchedAt` from the public take schema in `apps/site/src/lib/log/public-api.ts:132` and from every reader of it.** zod drops keys a schema does not name, so this works with the old Go. Run the site checks, expect no errors, and commit `site: public takes need no fetch time`.
- [ ] **Step 2: Add `TestAPublicTakeSendsOnlyDeclaredFields`.** A Discogs copy whose reading holds `release_id` and `folder` beside its declared fields. Expect the public item's take to hold neither, and no take to hold `fetchedAt`.
- [ ] **Step 3: Run, expect FAIL. Implement.**
- [ ] **Step 4: Run** `go test ./...`. Expected: PASS.
- [ ] **Step 5: Commit** `log: a public take sends only the fields its kind declares`.

## Stage 4: cuts

**Ships:** site first, then Go. The site commit of Task 9 deploys before the Go commits. Tasks 8, 10 and 11 are Go only.

### Task 8: Remove dormant endpoints and one-off tools

**Files:**
- Delete: `apps/log/internal/store/relations.go`, `apps/log/internal/sleeves/`, `apps/log/internal/platform/images/move.go`, their tests
- Modify: `apps/log/internal/api/api.go` (routes), `apps/log/internal/api/images.go`, `apps/log/internal/api/sleeves.go`, `apps/log/cmd/log/main.go`
- Modify: `apps/log/internal/store/items.go` (`DeleteItem`, `linkEditsNaming`)

- [ ] **Step 1: Delete these routes, their handlers and their store methods:** `POST`/`DELETE /admin/relations`, `DELETE /admin/items/{id}`, `POST /admin/backup`, `GET /images/{name}`, `GET /admin/albums/owned`. Delete the `import-sleeves` and `move-images` commands from `main.go`. Keep the code that reads existing `ap` link records.
- [ ] **Step 2: Run** `go test ./...` and `go vet ./...`. Expected: PASS. Run `grep -rn "albums/owned\|/admin/relations\|/admin/backup" apps/site/src`. Expected: no match.
- [ ] **Step 3: Update ADR 17** (remove the `import-sleeves` and `move-images` bullets; say the old sleeve photos were imported once) **and ADR 2** (the old image link redirect is the site's).
- [ ] **Step 4: Commit** `log: endpoints and one-off tools that nothing calls are gone`.

### Task 9: Remove dead knobs

**Files:**
- Modify: `apps/log/internal/store/settings.go`, `apps/log/internal/world/kind/kind.go`, `apps/log/internal/world/kind/*.go`, `apps/log/internal/store/reads.go:112-135`, `apps/log/cmd/log/main.go`, `apps/log/internal/platform/revalidate/revalidate.go`
- Modify: `apps/site/src/app/admin/settings/Settings.tsx`, `apps/site/src/lib/log/public-api.ts`, `apps/site/src/lib/log/admin-api.ts`

**Interfaces:**
- Produces: `kind.RankedAxis = "prestige"` and `kind.DefaultAxes = []string{"prestige", "quality"}` as package values. The fields `Kind.RankedAxis` and `Kind.DefaultAxes` are gone.

- [ ] **Step 0: In the site only, stop sending** `listedPlaysCounted` from `Settings.tsx` and `admin-api.ts`, and remove the dropdown. Go reads a missing field as its zero value, so this works with the old Go. Run the site checks and commit `site: admin stops sending a setting with one value`.
- [ ] **Step 1: Remove** `KindSettings.ListedPlaysCounted` and `PlaysCountedForListing` from Go; the item filters `visibility`, `suggested`, `dismissal`, `tag` from the admin items query; the sync `onChange` parameter and `leaveTheSiteUntilTheWeeklyRefresh`; the notifier debounce. Stored settings that still hold `listedPlaysCounted` must still load: decode ignores the key.
- [ ] **Step 2: Add `TestStoredSettingsWithARemovedKeyStillLoad`** in `settings_test.go`.
- [ ] **Step 3: Run** `go test ./...` and the site checks. Expected: PASS.
- [ ] **Step 4: Commit** `log: settings and kind fields with one possible value are gone`.

### Task 10: Overlaps are a log line

**Files:**
- Create: `apps/log/internal/platform/db/migrations/0028_no_overlap_table.sql`
- Modify: `apps/log/internal/world/items.go:346-360` (`overlap`), `apps/log/internal/world/rekey.go:47`, `apps/log/internal/store/readings.go`
- Test: `apps/log/internal/world/editions_test.go`

- [ ] **Step 1: Change `TestTwoEditionsApWroteOnBothStayAsAnOverlap`** to assert the two items stay apart and `Report.Overlaps` names them. Remove its check of the table.
- [ ] **Step 2: Make `overlap` only append to the report; `RereadClaims` and `settle` log it with `slog.Warn`. Migration 0028 drops `item_overlap`.**
- [ ] **Step 3: Run** `go test ./...`. Expected: PASS.
- [ ] **Step 4: Commit** `log: an overlap is reported, not stored`.

### Task 11: Drop the legacy tables

**Files:**
- Create: `apps/log/internal/platform/db/migrations/0029_no_legacy_tables.sql`

- [ ] **Step 1: Stop and ask the owner** to confirm that the newest R2 backup holds `legacy_claim`, `legacy_relation`, `legacy_observation`, `legacy_part`. Do not go on without a yes.
- [ ] **Step 2: Write migration 0029** that drops those four tables. Keep `number_score_archive`, `moment_archive`, `moment_ref_archive`.
- [ ] **Step 3: Run** `go test ./...`. Expected: PASS.
- [ ] **Step 4: Commit** `log: the old tables that nothing reads are gone`.

## Stage 5: the Listing module, Go side

**Ships:** Go only. Depends on stage 3. The old site keeps working: `rank`, `order` and `among=tiered` still answer until stage 7.

### Task 12: Pin the paging defect

**Files:**
- Test: `apps/log/internal/api/api_test.go`

- [ ] **Step 1: Add `TestAPageOfGamesIsCutFromThePlaceOrder`.** Three games in `S` ranked 1, 2, 3 with playtime 10, 20, 30 hours. `GET /public/items?kind=game&limit=2`. Expect the titles of ranks 1 and 2, with `place` 1 and 2.
- [ ] **Step 2: Add `TestEqualUnrankedValuesNeverRepeatAcrossPages`** (Review Focus 3). Four unscored games with equal playtime; pages of 2. Expect four different ids, highest id first.
- [ ] **Step 3: Run** `go test ./internal/api -run 'PageOfGames|EqualUnranked'`. Expected: the first fails, because the response has no `place` and the order is wrong. Commit the failing test only with the fix in Task 15.

### Task 13: The pure listing

**Files:**
- Create: `apps/log/internal/listing/listing.go`, `apps/log/internal/listing/order.go`, `apps/log/internal/listing/listing_test.go`
- Modify: `apps/log/internal/world/kind/kind.go` (rename `Listing` to `ListedWhen`, every use)

**Interfaces:**
- Produces:

```go
type Row struct {
	ItemID       int64
	Visibility   Visibility
	Status       string
	Dismissed    Dismissal
	Prestige     Division
	Rank         int
	Scored       Scoring
	Copies       int64
	AlbumType    string
	HeardShare   int64
	Listens      int64
	RecentListens int64
	Plays        int64
	UnrankedValue int64
}

type Reason string
const ( ByRule Reason = "by-rule"; KeptByAp Reason = "kept-by-ap" )

type Presence string
const ( Listed Presence = "listed"; ShownNotListed Presence = "shown-not-listed"; Hidden Presence = "hidden" )

type Entry struct { id int64; place int; of int; reason Reason; heardThroughAlbum HeardThrough }
func (e Entry) ID() int64
func (e Entry) Place() int
func (e Entry) Of() int
func (e Entry) Reason() Reason

type Listing struct { entries []Entry; byID map[int64]int; presence map[int64]Presence }
func Of(k kind.Kind, settings Settings, rows []Row) Listing
func (l Listing) Entries() []Entry
func (l Listing) Page(limit, offset int) []Entry
func (l Listing) Find(id int64) (Entry, bool)
func (l Listing) Presence(id int64) Presence
func (l Listing) HeardThroughAlbums() []Entry
```

`Settings` holds what the rule reads: shown statuses, `ListedFromPlays`, band floors. `Visibility`, `Dismissal`, `Scoring` (a score on any axis or none), `Division` and `HeardThrough` are small string enums in this package, with no booleans. There is one row for every entry of the kind, dismissed ones included, so `Presence` can say `hidden`. `Division` is the prestige division index, with an `Unscored` value that sorts after every division.

- [ ] **Step 1: Write table tests in `listing_test.go`,** one row per case, each asserting `Presence`, and `Place`/`Of` where listed:
  - owned `auto` album with a status not shown: listed, `KeptByAp`;
  - `private` album that ap scored and owns: hidden (Review Focus 2);
  - dismissed item with a score: hidden;
  - album heard through, type `album`, band not noise: listed `ByRule`; type `single`: shown not listed;
  - track under `ListedFromPlays`: shown not listed; scored track under it: listed;
  - games: ranked `S` 1, ranked `S` 2, unranked `S` with 50 h, ranked `A` 1, unscored with 500 h: places 1 to 5 in that order, `Of` 5;
  - a quality score alone does not move an unscored game;
  - artists: order by `UnrankedValue` only, a ranked `S` artist with low listening stays low;
  - empty rows: `Entries()` empty, `Page(100, 0)` empty (Review Focus 1).
- [ ] **Step 2: Run** `go test ./internal/listing`. Expected: FAIL, the package does not build.
- [ ] **Step 3: Implement `Of`.** Listed rules per `kind.ListedWhen` come from `store/public.go:161-197` (`listedWhere`, `listedOrKeptByAp`, `bandedWhere`), translated to Go. Visibility comes from `store/public.go:144`. Order per `kind.Leading`: prestige-led sorts by `Prestige`, then `Rank` with 0 last, then `UnrankedValue` descending, then id descending; music sorts by `UnrankedValue` descending, then id descending.
- [ ] **Step 4: Rename `kind.Listing` to `kind.ListedWhen`** across the module.
- [ ] **Step 5: Run** `go test ./...`. Expected: PASS.
- [ ] **Step 6: Commit** `log: one listing decides what a kind lists and in what order`.

### Task 14: Load the rows and serve the listing from the store

**Files:**
- Create: `apps/log/internal/store/listing.go`, `apps/log/internal/store/listing_test.go`
- Modify: `apps/log/internal/store/publicorder.go` (the cache keeps `listing.Listing` by kind)
- Delete from `apps/log/internal/store/public.go`: `publicWhere`, `listedWhere`, `listedOrKeptByAp`, `bandedWhere`, `tieredWhere`, `shownWhenAutoOf`. Keep `Tiered` until stage 7: it now answers with the listing entries that have a score on one of the kind's tier axes, in listing order.
- Modify: `apps/log/internal/store/timeline.go` (`timelineRanked` reads `HeardThroughAlbums`), `apps/log/internal/store/genres.go`
- Delete: `bandOf` in `apps/log/internal/store/reads.go` if `attachReadScores` can read the band from the listing row; otherwise leave it and note why in the commit message.

**Interfaces:**
- Produces: `func (s *Store) Listing(ctx context.Context, k kind.Kind) (listing.Listing, error)`. `PublicItems`, `CountPublic`, `PublicIDs`, `KindsWithSomethingPublic` read it. `MadeBy` intersects `MadeOfKind` with `Listing.Entries()` in that order.

- [ ] **Step 1: Add `TestListingRowsReadEveryColumn`.** One album with every row field set through the store's own writers; expect the loaded `listing.Row` to equal the expected struct.
- [ ] **Step 2: Run, expect FAIL. Implement `loadRows(ctx, k) ([]listing.Row, error)`** with one query per kind, and `Store.Listing`.
- [ ] **Step 3: Run** `go test ./...`. Expected: PASS. `listed_test.go` loses its fake proposers where the listing tests now cover the case.
- [ ] **Step 4: Commit** `log: the store loads plain rows and the listing decides`.

### Task 15: Public builders take listing entries

**Files:**
- Modify: `apps/log/internal/api/public.go`, `apps/log/internal/api/playhistory.go`
- Test: `apps/log/internal/api/api_test.go`, `apps/log/internal/api/parts_test.go`

**Interfaces:**
- Consumes: `listing.Entry`, `Store.Listing`.
- Produces: `PublicItem` gains `Place int` (`json:"place"`) and `Of int` (`json:"of"`), and keeps `rank` and `order` until stage 7. The item page gains `Neighbours struct { Previous, Next *PublicLink }` (`json:"neighbours"`), where `PublicLink` is `{ Title, Slug, Kind }`. `publicItem`, list rows, parts, wholes, creators, editions and works take `listing.Entry`; a part with no entry becomes the title-and-duration part.

- [ ] **Step 1: Add `TestEveryIdInAPublicResponseIsListed`.** Seed listed and unlisted albums, tracks and artists. Fetch the kind lists, every listed item page, and parse every id and slug from each body. Expect every one to be in `Store.Listing` of its kind.
- [ ] **Step 2: Add `TestAnUnlistedTrackOnAnAlbumHasOnlyTitleAndDuration`** and **`TestAnArtistsPlayHistoryCountsListedTracksOnly`.**
- [ ] **Step 3: Add `TestAnItemPageCarriesItsNeighbours`:** place 2 of 3 has `previous` place 1 and `next` place 3.
- [ ] **Step 4: Run** `go test ./internal/api`. Expected: Task 12's test and these fail.
- [ ] **Step 5: Implement.** Delete `entryRule`, `publicRule`, `publicRanks`, `publicPlaces` and `numberCellOf`. Fill `rank` from the place and `order` from the place, so the old site still renders.
- [ ] **Step 6: Run** `go test ./...`. Expected: PASS.
- [ ] **Step 7: Commit** `log: every public response is built from listed entries and carries the place of N`.

### Task 16: Admin presence comes from Go

**Files:**
- Modify: `apps/log/internal/api/entries.go`, `apps/log/internal/store/listed.go`
- Test: `apps/log/internal/api/api_test.go`

**Interfaces:**
- Produces: admin entry rows and the `PATCH /admin/items/{id}/entry` response carry `presence` (`listed`, `shown-not-listed`, `hidden`).

- [ ] **Step 1: Add `TestAdminEntriesSayTheirPresence`:** an owned `auto` album with an unshown status says `listed`.
- [ ] **Step 2: Run, expect FAIL, implement, run `go test ./...`, expect PASS.**
- [ ] **Step 3: Commit** `log: admin rows say whether the entry is listed`.

## Stage 6: the site reads the listing

**Ships:** site only. Depends on stage 5 being deployed.

### Task 17: Lists, tiers, overview, neighbours and sitemap use the place

**Files:**
- Modify: `apps/site/src/lib/log/public-api.ts` (schemas; remove `tiered`), `apps/site/src/lib/log/present.ts` (`byRank`), `apps/site/src/app/(site)/log/[kind]/view.ts` (`RANK_SORT`, `byListOrder`, `rankedFirst`, `tiersOf`, `overviewSort`), `apps/site/src/app/(site)/log/[kind]/setup.ts`, `apps/site/src/app/(site)/log/components/overview.ts`, `apps/site/src/app/(site)/log/[kind]/[slug]/page.tsx`, the `InView` neighbour component, `apps/site/src/app/sitemap.ts`

- [ ] **Step 1: Add `place` and `of` to the public item schema. Make every order read `place`:** the `#` column, `byListOrder`, tier divisions on every axis, and the overview when the kind has no admin overview sort. Delete `rankedFirst` and `byRank`.
- [ ] **Step 2: The tier view reads the listing in chunks and groups by division.** Delete `logPublic.tiered`.
- [ ] **Step 3: The item page reads `neighbours` from the item response.** Delete the page-1 neighbour lookup.
- [ ] **Step 4: The sitemap pages through `logPublic.chunk` until a chunk is short.**
- [ ] **Step 5: The list header, the overview link and the tier header all show `of`.**
- [ ] **Step 6: Run** `pnpm --filter site lint` and `pnpm --filter site exec tsc --noEmit`. Expected: no errors. Run `pnpm --filter site dev` against the live API and check `/log/game` and `/log/game?view=list`: Puzzle Agent is fifth, `#` runs 1 to 17 with no gaps, and every count says 207 (or the live N).
- [ ] **Step 7: Commit** `site: lists, tiers and the overview follow the place Go sends`.

### Task 18: The admin badge comes from Go

**Files:**
- Modify: `apps/site/src/app/admin/entries/Entries.tsx`, `apps/site/src/app/admin/entries/Editor.tsx`, `apps/site/src/lib/log/present.ts`, `apps/site/src/lib/log/admin-api.ts`

- [ ] **Step 1: Read `presence` from the admin rows and the save response. Delete `presenceOf` and `Presence`.** The Editor shows the saved presence and updates it after save.
- [ ] **Step 2: Run the site checks.** Expected: no errors.
- [ ] **Step 3: Commit** `site: admin shows the presence the log decides`.

## Stage 7: Go drops the old fields

**Ships:** site first, then Go. Depends on stage 6 being deployed. The site commit removes `rank` and `order` from the schema; then Go stops sending them.

### Task 19: Remove `rank`, `order` and the `tiered` reach

**Files:**
- Modify: `apps/log/internal/api/public.go` (`PublicItem`, `publicAmong`)
- Modify: `apps/site/src/lib/log/public-api.ts` (drop `rank`, `order`)

- [ ] **Step 0: In the site only, remove `rank` and `order` from the public item schema and every reader.** Run the site checks and commit `site: public items need no rank`.
- [ ] **Step 1: Add `TestAPublicItemCarriesNoRank`:** the body has no `"rank"` and no `"order"`. `among=tiered` answers 400.
- [ ] **Step 2: Run, expect FAIL, remove the fields and the `Tiered` reach, run `go test ./...`, expect PASS.**
- [ ] **Step 3: Remove the `target` marker from ADR 19's status.**
- [ ] **Step 4: Commit** `log: pages get a place, never a rank`.

## Stage 8: ADR lines name their tests

**Ships:** tests and docs only. Depends on stage 7.

### Task 20: A test checks the ADR test names

**Files:**
- Create: `apps/log/adr_test.go` (package `log_test` at the module root)
- Modify: `docs/log/adr/*.md`

**Interfaces:**
- Produces: in every ADR, every bullet under `## Decision` ends with `(TestName)`, `(TestA, TestB)` or `target`.

- [ ] **Step 1: Write `TestEveryAdrDecisionNamesARealTestOrATarget`.** It reads `../../docs/log/adr/*.md`, takes each bullet under `## Decision`, and fails when a bullet has neither a test name nor `target`, or when a named test is not declared as `func TestName(` in any `_test.go` under `apps/log`.
- [ ] **Step 2: Run it.** Expected: FAIL, listing every bullet.
- [ ] **Step 3: Add the names, one ADR per commit.** For each bullet, search the `_test.go` files under `apps/log` for a test whose name or assertions check that decision. Where no test exists and the code does the decision, write the test. Where the code does not do it, write `target`. Keep the existing `target` markers that stages 1 to 7 did not remove.
- [ ] **Step 4: Run** `go test ./...`. Expected: PASS.
- [ ] **Step 5: Commit** `docs: every log decision names the test that checks it`.

## Stage 9: one baseline migration

**Ships:** Go only. Depends on stage 4 (migrations 0027 to 0029 exist) and the owner's test against a copy of the live database.

### Task 21: Squash migrations 0001 to 0029

**Files:**
- Create: `apps/log/internal/platform/db/migrations/0030_baseline.sql`
- Delete: migrations `0001` to `0029`, `db/migrations_test.go` and the other migration tests
- Modify: `apps/log/internal/platform/db/db.go` (`MigrateUpTo` goes, `migrate` stays)

- [ ] **Step 1: Generate the baseline** from a fresh database migrated to 0029 with `sqlite3 <db> .schema`, keeping table, index and view order.
- [ ] **Step 2: Add `TestABaselineDatabaseMatchesAMigratedOne`** before deleting the old files: the schema of a fresh baseline database equals the schema of one migrated 0001 to 0029. Run it. Expected: PASS.
- [ ] **Step 3: Make `migrate` skip the baseline when `user_version` is 29 or more,** and set `user_version` to 30 after the baseline on a fresh database.
- [ ] **Step 4: Delete the old migrations and their tests, and the equality test.** Run `go test ./...`. Expected: PASS.
- [ ] **Step 5: Ask the owner to copy the live database, run the new binary against the copy, and confirm it starts and serves `/public/kinds/game`.** Do not commit it without that yes.
- [ ] **Step 6: Commit** `log: the schema starts from one baseline`.
