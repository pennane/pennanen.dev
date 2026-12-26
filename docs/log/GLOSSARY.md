# things as ap saw them — glossary

The words used for the log, in code and in conversation. If a word here
disagrees with the code, one of them is wrong. Where the code does not do
yet what an ADR decides, the ADR marks that decision `target`. Where a word
replaces older ones still in code, its entry says which.

## Layers

**Layer** — one of five, each reading only those below: records, world,
takes, rules, presentation ([ADR 3](./adr/0003-the-layered-model.md)).

**Record** — what a source said, kept as received: a claim or an
observation. Layer 1. Sources write nothing else.

**World** — what the log knows about things: items, their kinds, fields and
links. Layer 2, derived from records.

**Take** — ap's opinion of a thing. Layer 3. ap writes takes, and corrects
the world through `ap` records; nothing else.

**Rule** — a pure function in a source's module from its stored records to
proposals, rerun after a sync of its source that changed data. Layer 4.

**Presentation** — what public pages show and how. Layer 5, stored as the
projection.

**Derive** — work out a derived layer from the ones below it. Each source
has a derive from its readings to items, fields and links.

**Dirty** — touched by a new record or take and waiting to be derived again,
with its one-step neighbours through links.

**Rebuild** — derive everything from records and takes again. Runs at start
when a derive, reader, rule or projection version changes.

## Records

**Source** — somewhere data comes from: Steam, IGDB, TMDB, Letterboxd,
Spotify, or `ap` by hand. A source writes records three ways: put a claim,
remove a claim (which leaves an observation), observe.

**`ap` record** — ap correcting the world: a field override, an item added
by hand, a match answer, a link edit. Read by the world like
any source's records, and as irreplaceable as takes.

**Identity** — `(source, external id)`: what a record is about. _`igdb:1942`,
`tmdb:603`, `isrc:GBUM71029604`._

**Claim** — what one source says now about one identity, exactly as
received. Never edited; a re-sync replaces it whole. Its `changed_at` is
set on put-claim when the new reading differs from the stored one;
re-reading never moves it. _Steam claims 412h._

**Observation** — something a source said at one moment, kept for good:
_Pendulum in the 4-week top 5 on 2026-03-14_, _watched Heat again on
2026-02-01_. Claims say how things are now; observations say what happened
when.

**Reading** — what a source's reader takes from one claim, stored beside it
and tagged with the readers version. Everything above records reads
readings, not claims.

**Top list** — one observation of a Spotify top list: a range, a day, its
entries in place order and its depth ([ADR 11](./adr/0011-top-lists-are-stored-once-per-change.md)).
Written only when the entries differ from the newest stored list of that
range. A list is current from its day until the next one.

**Top lists checked** — one observation per day the sync looked at the top
lists. It says which days a list was still current.

**Depth** — how far down a top list was fetched: `top-100`, or `all` for
lists recorded before 2026-11-25.

**`spotify-track-id`** — an identity with no claim of its own: a Spotify
track id, named by an album's tracklist so its tracks link to it.

**Outside take** — ap's take recorded on another site, kept as claims from
its own source (`letterboxd-take`, `steam-take`), apart from what the site
says about the thing. Shown alongside the entry, never merged into it.

**Discogs** — ap's record collection. A pressing per release, an outside
take per copy. Its covers are linked from Discogs, never stored.

**Pressing** — one Discogs release of an album; an album can have several.

**Copy** — one entry in ap's collection, a `discogs-take`.

**`copies`** — how many copies of an item ap owns; an artist's is the sum of
its albums'.

## World

**Item** — something that can be seen: a game, a film, an album. The records
that share an identity. It has a stable id and slug, a kind, and a set of
identities; opinions live elsewhere.

**Kind** — what sort of item it is. A kind decides its fields, statuses,
identity source, unranked order and rules. Kinds are defined in code; their
**title**, **description** and axes are set in admin. There is no catch-all
kind: something that fits no kind waits until it gets one.

**Field** — one fact about an item, declared by its kind, with a **field
type** (text, int, number, partial date, string list, url, external id,
picture), a **reach**
(everyone, or **only ap**: Steam playtime) and, for a picture, a shape.

**Verdict** — the value that wins for a field. Sources are ranked per field;
the highest-ranked one with a value wins, and ap's override ranks first,
always. _Steam claims 412h, IGDB claims nothing, so the verdict is 412h._

**Inherited** — a field whose verdict, when no source of the item has a
value, comes from the item at the other end of a link of a declared type,
one step away. _An album with no genres shows its main artist's._

**Match** — linking records from different sources to one item. A sure match
is derived. One the rules miss is made by hand: ap's answer, a pick or
**no match**, is an `ap` record.

**Move** — an item's kind changing because its derivation changed. _A
Letterboxd film whose TMDB link says `tv` moves to `series`._ It keeps its
id and entry and goes to the bottom of its division.

**Fold**: two items found to share an identity becoming one, such as
editions of one release. The one ap wrote on keeps its id, under the shorter
slug, but a fixed slug goes first. A work's slug is fixed once its titles
have been looked up and one of its versions has been public. When ap wrote on both, they stay apart. _Replaces merge and parked
entry, which were never built._

**Link** — `from, to, type, origin`, plus a position for ordered types. The
graph of items. _Replaces relation, part and mention._

- **by** — an album is by its **main artist**, the first one credited.
  Spotify's "Various Artists" is never a main artist.
- **with** — every other artist credited on an album.
- **part-of** — ordered: a track on an album at its position.
- **mentions** — a link written in ap's prose. _Realm of the Mad God goes
  with Pendulum._

**Origin** — where a link comes from: a source, `ap`, or `prose`.

**Position** — where a link of an ordered type sits among its whole's
links. Only ordered types have one.

**Part / whole** — an item that is one piece of another, at a position the
whole decides. One recording can be a part of an album and a single, at a
different position in each. A part is an item like any other.

**Main release** — the best kind of release a track is on: an album, else a
single. Compilations never are. Main releases of played tracks are logged.

**Edition** — one of the Spotify albums that are the same release: same
main artist, release type and title, the title read without its **edition
marks** (a trailing remaster, deluxe, anniversary, bonus or similar note in
brackets or after " - "; never one that also says remix, live, soundtrack,
broadway, cast, international, acoustic, instrumental, demo, orchestral,
a cappella, karaoke, session, commentary or Taylor's). Editions are one album, titled without the marks;
ap's word on one keeps it when they fold. The album page lists its editions
when it has two or more.

**Listed from** — tracks only: the fewest plays a track needs to show in
the track list. What has fewer has no page. What ap scored or made public
is always listed.

**Tracks that count** — an album's tracks of a minute or more, leaving out
extra versions named as remixes, edits, demos, live or bonus tracks unless
the whole album is such.

**Heard through** — an album of which ap heard 80% or more of the tracks
that count, on its best edition. A track is heard when a play has its
Spotify id, when a play on the same album, on any of its editions, has the
same title apart from case and edition marks ("Battery - Remastered" is
"Battery"), or when ap marked it listened.

**Back to back plays** — on an edition heard through, the fewest plays of
any heard track that counts, leaving out tracks ap marked listened.

**Sleeve** — the front and back of an owned album as ap photographed them.
The public album turns it when it has both photos, shows the front still when
it has one, and shows the cover when it has none.

**Sleeve photo** — one of an album's two sleeve photos, front or back, or a
book's or an author's front: an ap record, kept as the original in the
originals bucket and as an 800 px display size in the images bucket. The
record holds only their names.

**Images bucket** — the public R2 bucket of every image a page shows, apart
from the backups bucket. Images are named by a hash of their content and shown
from its `r2.dev` address. The VPS stores and serves none.

**Originals bucket** — the private R2 bucket of sleeve originals, which may
carry GPS in their EXIF. Never public, never shown.

## Takes

**Entry** — ap's take on one item, at most one per item: visibility, scores,
rank, blurb, prose, time spent.

**Logged / known** — an item with an entry is logged; one without is only
known: a sync came across it, but nobody put it in the log. Logging is
one-way: a source that logged an item never unlogs it. An entry records what
logged it: `ap` or a rule.

**Status** — where ap is with the item, regardless of what ap thought of it.
Each kind has its own set; most start at `untriaged`. A status is ap's
choice or a proposal's, whichever word is newest.

**Status choice** — a status ap picked, with when. Kept if the item moves to
a kind without that status, and set aside until it moves back.

**Dismissal** — "this doesn't belong in my log", like Wallpaper Engine in a
Steam library. A take, not a status: only ap applies it (a hint may suggest it), and
nothing overrides it. The
item is kept so syncs don't bring it back, but never shows. _Replaces the
`dismissed` status._

**Tag** — a free-form label on an entry: `favorite`, `comfort`,
`formative`. Nest with a slash: `favorite/all-time`. What an item _is_
(`co-op`) is a field, not a tag. A tag is there by ap's **tag choice** or a
proposal's, whichever word is newest.

- `another-shot` — ap wants to try it again, whatever its status.
- `idled` — a game ap ran for trading cards, whether or not ap also played it.

**Link edit** — ap adding a link or suppressing one; an `ap` record. The log
reads the link edits it holds. Admin has no way to write new ones.

**Match answer** — ap's pick of the item a record is about, or no match, so
nobody asks again; an `ap` record.

**Time spent** — ap's word on how long it took: `not-enough`, `a-bit`,
`just-right`, `a-lot`, `too-much`. A judgment, not a measurement.

**Blurb** — public text, written for others, shown on the item's page.

**Prose** — what ap writes about an entry: one Markdown document, with images
and links to other items, public exactly when the entry is. Pages call it
_visions_; each passage is a vision.

**Visibility** — whether an entry shows: `auto` (by its kind's shown
statuses), `public` or `private`. Prose follows its entry.

## Rules

**Proposal** — what a rule says an item should have: a status, a tag, a
dismissal or an entry, with who says it and when its value last
changed. Its time comes from records, never from when it was derived.
_Replaces `status_set_by`, tag `added_by`, `StatusComputedBy`, hints,
suggestions and the match queue._

**Applying / suggesting** — a proposal's strength. Applying takes effect on
its own; suggesting waits in triage for ap's yes.

**Newest word** — how a status, tag or link is decided: among ap's choice and
the applying proposals, the one that changed most recently wins. Saying the
same again is not a change; a proposal with no known time is older than
ap's choice ([ADR 7](./adr/0007-proposals-and-the-newest-word.md)).

**Withdraw** — a source no longer saying something removes its proposal; the
next word down decides.

**Measure** — a number a rule derives for an item's field from records
(listening). A field's value is ap's override, then the kind's sources, then
the measure. Each run of a source's rules replaces all of its measures.

**Hint** — a suggesting proposal for a game during triage, which only ap's
yes applies. Four rules hint: `likely-played` and `likely-never-played` say a
status, `likely-idled` says the tag `idled` and the status `never-played`, and
`likely-not-a-game` says dismissal.

## Scoring

**Axis** — one dimension something can be scored on. Made, named and ordered
in admin and shared by every kind that uses it; each kind picks its axes. A
key, set once, and a name ap can change.

**Division** — a named slice of an axis, in order from best. Axes start with
`S`, `A`, `B`, `C`, `D`, `F`. There is no number behind a division.

**Score** — the division an entry sits in on one axis. Always optional.

**Prestige** — the axis that orders things: how high something stands for
ap, all told. Not quality: a masterpiece can bore, trash can delight. The
one axis with ranks.

**Quality** — the axis for how well made something is, whatever ap thought.

**Rank** — an entry's order in its kind's prestige order, across all
divisions. Strict: no ties. Never across kinds. An input to the listing of
a kind that prestige leads; no page shows it
([ADR 19](./adr/0019-a-kind-has-one-listing.md)).

**Unranked order** — the number field a kind orders its unranked entries by,
highest first, at the bottom of their division: playtime for games,
listening for artists and albums, plays for tracks. Equal values go by item,
never edit time. Public pages get the place, never the value.

**Leading**: what orders a kind's listing. Prestige leads games, movies and
series: division, then rank, then the unranked order. The unranked order
alone leads artists, albums and tracks.

**Derived axis** — an axis read from a number field through a **floor** per
division, best first: the lowest value that lands there. Never set by hand,
never ranked. One read from an outside take suggests a division while ap
rates. A band axis reads each kind's bands instead of floors. _Replaces
outside, crowd and activity axes._

**Listening** — how much ap listened to an album or artist lately: decayed
plays, where each play counts half as much for every half-life it is older,
measured from now. Albums count full listens, with each song's plays
decayed; artists the plays of the tracks they are `by`. Stored in
thousandths, only ap sees it. _Replaces the `spotify-listening` claim._

**Half-life** — set per kind in admin; albums 1 year, artists 91 days.

**Listens** — plays for artists, full listens for albums, counted in total
and in the last 90 days, without decay. Stored in thousandths.

**Full listen** — an album has as many full listens as the plays that 80% of
its tracks that count reach (no tracks under a minute, no remixes, bonus
tracks or other extra versions), on the edition where that is highest. A
track's plays are its own plus the same song's on the album's other
editions; tracks ap marked listened are left out.

**Band** — when and how much ap listened to an album or artist, one of six,
best first: akuutti (`Acute`, in the last 90 days), vanha kunnon
(`OldFaithful`, in total), vierailijana (`Visiting`, in the last 90 days),
joskus (`Sometimes`, in total), harvoin (`Seldom`, in total) and melua
datassa (`Noise`). Each band but the last has a floor of listens in its
window; the first floor that holds wins, and the rest are noise. Floors are
set per kind in admin. The names are the band axis's division names.

**Timeline**: the monthly top 10 of albums or artists by listening, replayed
at the end of every month in UTC, with now as the last point. It sends
ranks and plays, never the listening itself.

**Timeline scores**: what a rule pass stores for the timeline: per month and
per year, the items in score order until 30 of them rank, and each item's
peak month. A request ranks them with the eligibility of that moment
([ADR 16](./adr/0016-the-listening-timeline.md)).

**Genre tree** — artists' Spotify genres, each under its **parent**: the
longest ending of its name that is a genre ("finnish pop" under "pop"), or
a **parent link** written in code where endings miss (bebop under jazz). A
genre's share is the plays of listed artists in it or under it; its
**itself** is the artists tagged with it and none of its subgenres. Genres
under 1% of plays are left out ([ADR 18](./adr/0018-genres-form-a-tree.md)).

**Quiet month**: a month with fewer than 30 plays, counting every play. It
keeps the ranking of the month before it, and the timeline starts at the
first month that is not quiet.

## Presentation

**Projection** — what each public page shows, resolved in Go and stored.
_Replaces `/public/presentation` and the site's own resolving._

**Shown statuses** — the statuses of a kind whose `auto` entries show, set
in admin.

**Listing**: a kind's listed items in one order, each with its place. Pages,
counts, tier lists, the overview and the timeline read it. Nothing else
decides what is listed or in what order
([ADR 19](./adr/0019-a-kind-has-one-listing.md)).

**Tier list** — a kind's listed entries laid out by division on one axis,
best first, in listing order inside each division; entries with no score on
that axis are left off.

**Place** — an item's number in its kind's listing, 1 to N, where N is the
count of listed items. The `#` column shows it for every kind. A filter or
search does not renumber it.

**Overview** — the log's front page: the first entries of each kind's
listing, unless the kind has an overview sort set in admin. Admin also sets
where a kind is listed: on the front page, only on its own page, or nowhere.
A kind listed nowhere has no list page; its items keep theirs.

**Picture** — a field that is an image, with a **shape**: `tall` (a poster
or box art), `wide` (a Steam cover, a film's backdrop) or `square` (an
album cover, an artist). A **tile** is the picture a tier list shows, tall
first; a **banner** the one a row or an item page shows, wide first.

**Bucket** — a fixed slice of a number field for filtering, set per field
in code; a link names it by its bounds (`tracks=7-10`, `tracks=15-`).

**Tag title** — what public pages show for a tag; the tag itself is its id.

**Play history** — what a track's or album's public page shows of its
plays: how many, the month first heard, the day last played and the plays
of every month between. A day is the finest it gets; an album's is its
tracks' together.

## Kinds

**game** — identity IGDB. Statuses `untriaged`, `never-played`,
`maybe-played` (the honest answer when ap can't remember), `playing`,
`played`, `finished`, `dropped`. Pictures: Steam cover (wide), IGDB poster
(tall). Unranked order: playtime. No description field: the log shows ap's
words, not a summary.

**movie** — identity TMDB film. Statuses `untriaged`, `want`, `watched`.
Pictures: poster (tall), backdrop (wide).

**series** — a TV series as a whole; identity TMDB series (`tmdb-tv`), which
TMDB numbers apart from films. Statuses `untriaged`, `want`, `watching`,
`watched`, `dropped`.

**artist** — identity Spotify artist. Statuses `listening`, `listened`.
Picture: square. Unranked order: listening. Measures `plays`: the plays of
the tracks it is `by`; a `with` credit adds none. Listed when its band is not noise, or when ap
scored it or made it public.

**album** — identity Spotify album. Statuses `untriaged`, `want`,
`listened`. Cover: square. Inherits genres through `by`. Unranked order:
listening. Listed when its release type is album, it is heard through and
its band is not noise, or when ap scored it or made it public.

**track** — a recording, the same item on every release it appears on,
identity its ISRC, or its Spotify id when it has none. Remasters and live
versions have their own ISRCs and stay apart. Statuses `untriaged`,
`listened`. Logged `listened` from its first play. Linked `by` its first
artist and `with` the rest. Measures: `plays`, and `all_time_rank`, its
place in the newest all-time top list; both are shown per track on the
album's page.

**book** — one version of a work that ap met: a print edition, an audio
version, a play. Statuses `untriaged`, `want`, `reading`, `read`, `dropped`.
Scored and shown from `reading`. Its picture is a photo of ap's copy, or a
plain cover drawn from its title and author ([ADR 20](./adr/0020-books-are-versions-of-works.md)).

**work** — what a book's versions share: English and original title, first
year, the public page and its address. No status, rating or entry of its own.

**version** — a book of a work. Its page section is an anchor on the work's
page.

**main version** — the version that speaks for its work in lists, tiers and
the page heading: the first one ap rates, else the oldest that shows. ap
switches it by hand.

**contains** — a collection listing, by hand, the works in it.

**read in** — a version of a story marked as read in a collection.

**author** — a kind of its own, identity the Wikidata id, or the name until
ap matches it. Linked `by` and `with` from books. Statuses `untriaged`,
`want`, `reading`, `read`, set by a rule from their books.

**main author** — the author a book is `by`, the others being `with`. With
several names it is whom Finna or Wikidata gives as the writer.

**book edition** — the publisher, year, pages, translator, format and ISBN of
a version. Not the same as an album's **edition**.

**guessed and chosen** — a book edition is guessed from the first import,
showing only title and format, or chosen by ap, showing everything. The newest
word wins.

**book site** — somewhere ap's books are kept: StoryGraph, Goodreads. Each has
a reader into one neutral shape.

**held row** — an import row left out of the log until ap answers: a probable
swap of editions, or a row that fits several books.

**reading list** — the wanted works, public at `/log/book/to-read`, newest
wanted first, with no rating, place or edition details.

## Sources

**Steam** — the library, nightly. Every owned game is logged. Playtime is
only ap's. Achievements are fetched once at first import and then only for
games whose playtime changed. Reviews come from the community reviews pages
as `steam-take`: recommendation (`recommended`, `not-recommended`), review,
date, and hours at review time, which are only ap's. Reviews posted this year
lack the year; it's taken as the current one. A review of a game not in the
library is a sync problem, never a new item.

**IGDB** — game identity. Matches Steam app ids through IGDB's external
games; that match is sure. Quick-add searches it, leaving out DLC, bundles,
packs, updates and editions; remakes, remasters and ports are separate
games. Gives title, release date, genres, developers, platforms, pictures.

**TMDB** — film and series identity. A Letterboxd film is matched by the id
in its diary entry, then by the TMDB link on its Letterboxd page (which also
tells a series from a film), then by title and year when exactly one film
has both. The rest are tried again each night.

**Letterboxd** — ap's films. Watched → `watched`; watchlist → `want` for a
film not yet watched: applying proposals. A watched film on the watchlist
stays `watched` and proposes `another-shot` instead, withdrawn after a
later diary watch or an export without it. Nightly syncs
see only page one of the watchlist; an uploaded export ZIP settles the rest.
Ratings, likes and reviews are `letterboxd-take`.

**Spotify** — music, nightly. Top lists (each stored when it changes), a
top lists checked row per day, plays, saves and unsaves are observations.

- Every artist ever in a top-artist list, the main artist of every saved
  album, and every artist credited on a played track, Various Artists aside,
  is logged. An artist is `listening` while it is in the 4-week list current
  on the newest checked day, `listened` otherwise.
- Every saved album is logged, `want` until any of its tracks has been in a
  top-track list or played, then `listened`. Unsaving withdraws nothing.
- Top lists are fetched 100 deep and stored when they change. Top lists
  decide artist status and tracks' all-time rank; they do not weigh
  listening.
- The `listening` and `listened` checks read every place of a list, not
  only the first 100.
- Every played track is fetched and logged `listened` from its first play.
- The **streaming history** export lands as plays of 30 seconds or more
  from before the oldest hourly play, keyed `history-play:`.
- Tracklists are fetched for logged albums only, in batches of 50 when out
  of step.
- The refresh token is a stored secret.

**`matched`** — a record a sync writes when it finds that a record of
another source is about an item already known: `matched:<identity>`, about
both.

**`legacy`** — one record per item, `legacy:item/<id>`, written once when
today's data was adopted: the identities and links the old tables held that
no derive explains.

## Doing

**Triage** — one card at a time through suggesting proposals and untriaged
entries, for every kind, with bulk actions.

**Rating** — giving a shown entry its scores, one card at a time: pick a
division, then answer _better or worse than X?_ until it has a rank.

**Quick-add** — adding an item by searching its kind's catalogue (IGDB for
games, TMDB for films and series), or by title alone when there is nothing.

**Sync** — fetching fresh records from a source, nightly and on demand. Its
last **sync report** (state, counts, problems, last success) survives
restarts; admin warns when a sync failed or hasn't succeeded in two days.

**Stored secret** — a credential that rotates (the Spotify refresh token),
kept in the database and replaced from admin or by the sync, not set in env.
