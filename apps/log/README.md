# log

The service behind *things as ap saw them*. Words: [docs/log/GLOSSARY.md](../../docs/log/GLOSSARY.md).

```sh
go test ./...
LOG_ADMIN_TOKEN=dev go run ./cmd/log
```

Settings are environment variables; see [deploy/env.example](deploy/env.example). Anything left empty switches its feature off.

## Deploy

Pushing to `main` under `apps/log/` tests, builds and ships the binary to `/opt/log/log` and restarts `log.service`. Data lives in `/var/lib/log/log.db`, images live in the images bucket, not on the VPS.

At start the log listens first (`log listening`), then re-reads claims, rebuilds the world when readers changed and runs every rule. Until that is done (`log serving`), `/public/*` answers 503 with `Retry-After`; `/health` and `/admin/*` answer as usual.

Once per VPS:

1. `/opt/log/.env` from `deploy/env.example`, `chmod 600`.
2. Caddy:
   ```
   api.log.pennanen.dev {
       reverse_proxy localhost:3005
   }
   ```
   then `systemctl reload caddy`.
3. Netlify DNS: `A api.log 134.209.254.153`.
4. This repo's GitHub settings: secret `VPS_SSH_KEY`, variables `VPS_HOST` and `VPS_HOST_KEY` (same values as the chess repo).
5. R2: a backups bucket with a lifecycle rule expiring `backups/` after 30 days, a public images bucket (`IMAGES_R2_*`, `IMAGES_PUBLIC_URL`) with `r2.dev` access, and a private originals bucket (`IMAGES_R2_ORIGINALS_BUCKET`) with no public access; both need a CORS rule allowing `PUT` from the admin.

## API

Admin routes need `Authorization: Bearer $LOG_ADMIN_TOKEN`.

| | |
|---|---|
| `GET /admin/kinds` | kind definitions, shown statuses and the axes each kind uses, with their divisions |
| `GET /admin/settings` | axes, per-kind settings and tag titles |
| `PUT /admin/settings/axes` | every axis `[{key, name, divisions: [{key, name}]}]` in order, divisions best first; a new axis or division without a key gets one from its name; `prestige` stays, and an axis or division in use cannot be removed |
| `PUT /admin/settings/kinds/{kind}` | `{title, description, statusesShown, axes}`, any left out stay as they are: the title its pages show, a Markdown description, shown statuses and the axis keys the kind uses, in order; a title is required; a ranked kind keeps `prestige`, and an axis with scores cannot be dropped |
| `PUT /admin/settings/tag-titles` | `{tag: title}` |
| `GET /admin/entries?kind=` | triaged, undismissed entries with only what the admin list shows, `rank` on ranked ones |
| `GET /admin/items?kind=&status=&visibility=&hint=&tag=&q=&needs=score` | items with verdicts and entries; `needs=score` lists played entries with no score, `needs=match` (with `kind`) unmatched ones |
| `POST /admin/items` | `{kind, title, fields}` |
| `GET /admin/items/{id}` | item with claims and relations |
| `DELETE /admin/items/{id}` | only an item made by hand; a book added by hand goes with its edition, credits, version and contents, and its work when nothing else is linked to it; a book with a row from a book site is 422 |
| `PATCH /admin/items/{id}/fields` | override fields; `null` removes; a book's English title, original title and first year are saved on its work, and an older one saved on the book goes |
| `PATCH /admin/items/{id}/entry` | `{status, visibility, blurb, prose, timeSpent, scores: {axis: division}, addTags, removeTags}`; prose is Markdown; a new division joins the bottom of it, `dismissed` clears scores |
| `PUT /admin/items/{id}/place` | `{division, index}` on the ranked axis; index 0 is the top of the division |
| `POST /admin/entries/change` | `{itemIds, change}` for bulk triage |
| `POST`/`DELETE /admin/relations` | `{fromId, type, toId}` |
| `GET /admin/igdb/search?q=` | IGDB games, each with `itemId` when already in the log |
| `POST /admin/items/from-igdb` | `{igdbId}`; 201 new, 200 when already in the log |
| `PUT /admin/items/{id}/igdb` | `{igdbId}`; 409 when another item has that game |
| `PUT /admin/items/{id}/igdb/none` | IGDB has no match; never asked again |
| `GET`/`POST /admin/sync/igdb` | match Steam games by app id: status / start |
| `GET`/`POST /admin/sync/steam` | sync status / start |
| `POST /admin/books/import/{site}` | the site's CSV as the body, at most 8 MB (`storygraph` is the only site; another is 404): the sync report `{name: "book-import", state, counts, problems}`; a file the reader refuses is 400 with its message and a larger one 413, neither changing anything |
| `GET /admin/books/held` | rows the import held back, `[{id, reason, title, authors, isbn, format, shelf, candidates: [{itemId, title, status, dismissal, row: {title, isbn, format, authors}, shown: {title, isbn, format, authors}}]}]`; `reason` is `probable-swap` or `fits-several`; `status` is the book's status, `dismissal` `kept` or `dismissed`; `row` is what the site's row said, `shown` what the book shows now; a book that took another held row of the site is no longer a candidate |
| `POST /admin/books/held/{id}` | `{decision: "same-entry", itemId}` (one of the row's candidates) or `{decision: "another-version"}`; 200 `{problems: []}` with the import's own lines for a status, shelf or edition that gave way (the shelf is dated the day the row was first held); an unknown decision, a field that does not belong to it or a book that is not a candidate is 422, a row already decided 404; when the rules fail after the answer is saved, 500 `{error, problems}` saying so, with the same `problems` |
| `GET /admin/books/unclear-authors` | `[{itemId, title, names}]`: books whose row names no author or several, with no credits settled by ap or a catalogue; dismissed books left out |
| `PUT /admin/books/{id}/credits` | `{main, with}`: credits settled by ap for every version of the work, then the author rule runs; answers `{main, with, settledBy}`; an empty main name, a blank name or a person named twice is 422, an item that is not a book 422 |
| `GET /admin/books/unchecked-titles` | `[{workId, itemId, title, authors, englishTitle, originalTitle, firstYear}]`: each work once, while a title it shows is not ap's or its first year comes from Open Library (it may be a translation's); `itemId`, `title` and `authors` are of a version that is not dismissed, and a title or year nobody knows is left out |
| `POST /admin/books/{id}/titles/accept` | the work's id: the titles and first year it shows become ap's; 204, also when they already are; an item that is not a work is 422 |
| `GET /admin/books/search?q=` | `{results: [{ref, title, authors, year, publisher, translators, isbn, itemId}], problems: []}`: Finna first, then Open Library, each ISBN once; `itemId` names a book already in the log (by ISBN, or by title and author when the result has none); a catalogue that does not answer leaves its results out and says so in `problems` |
| `POST /admin/items/from-book` | `{ref}` (`finna:<record id>` or `open-library:<edition key>`, fetched again by the server; `author` beside it names the author when the record names no writer, or Open Library lists several), or `{typed: {title, author, with, translators, publisher, year, pages, isbn, format, language}}`; optional `sameWorkAs` (a book's id) makes it another version of that book's work, with its credits. 201 with the item, or 200 with the book already in the log, 409 when that book is a version of another work than `sameWorkAs`; the edition is chosen and the credits settled by ap; a ref that no longer resolves, a missing title or author, a bad ISBN, year or format is 422, a catalogue that does not answer 502 |
| `GET /admin/books/{id}/edition` | `{standing, edition, suggested, workId, versions: [{bookId, title, format, language, version}], contents: [{workId, title, bookId}], readIn: {bookId, title}, alsoIn: [{bookId, title}]}`; `standing` is `guessed` or `chosen`; `suggested` is Finna's record for a guessed ISBN; `versions` main first, `version` `main` or `other`; `readIn` is null when none |
| `PUT /admin/books/{id}/edition` | `{confirm: "suggested"}` (the suggestion, else the edition as it stands), `{ref}` or `{typed: {title, translators, publisher, year, pages, isbn, format, language}}`; an edition from elsewhere than Finna forgets an older Finna record; answers as GET; an item that is not a book 422 |
| `PUT /admin/books/{id}/work` | `{decision: "same-work-as", bookId}` joins every version of this book's work into that book's work, or `{decision: "separate"}` gives the book a work of its own that Wikidata matching leaves alone; a work left with no versions is removed, its collections hold the other work instead, and that work takes its address unless its own is fixed; 200 `{problems: []}` naming what of ap's gave way and an address that is gone, also beside the error of a 500 |
| `PUT /admin/books/{id}/main` | makes the book its work's main version: the old one leaves the ranking, this one joins the bottom of its tier; answers as GET edition |
| `PUT /admin/books/{id}/contents` | the whole list, `[{bookId}, {title}]`; a title alone is a known work (an existing one of that title with a shared author, else a new one) and never an entry; answers as GET edition |
| `PUT /admin/books/{id}/read-in` | `{bookId}`: the collection the book was read in; `DELETE` clears it; a book's own work or a loop is 422 (also for contents); answers as GET edition |
| `GET`/`POST /admin/sync/book-facts` | ask Finna, Wikidata and Open Library about the books: status / start; an import, an add, an edition change and a held-row answer start it too, and so does 4am each night |
| `GET /admin/spotify` | `{connection}`: `not-configured`, `not-connected` or `connected` |
| `GET /admin/spotify/authorize?redirect_uri=&state=` | `{url}` to send the browser to on Spotify |
| `POST /admin/spotify/connect` | `{code, redirectUri}`; 204 once connected, 400 with Spotify's text when it refuses the code |
| `POST /admin/backup` | back up now |
| `POST /admin/images/presign` | `{images: [{name, destination}]}` (one to eight content-addressed names, `<sha256>.<jpg\|png\|webp\|gif>`, going to `shown` or `original`); `[{name, destination, url, contentType}]`: presigned `PUT` URLs into the images bucket, good for 10 minutes; the browser must send that `Content-Type` |
| `PUT /admin/items/{id}/sleeve/{side}` | `{original, display}`: `original` in the originals bucket, `display` in the images bucket; `DELETE` removes the side. An album takes `front` and `back`, a book and an author only `front` |
| `GET /admin/albums/owned` | owned albums with their Discogs artists and titles and their sleeve |
| `GET /images/{name}` | 301 to the image in the images bucket |
| `GET /public/items?kind=` | public entries; ranked ones carry `rank: {place, of}` counted among public entries; each carries `proseWords`, not the prose. A book is its work once, at its work's slug, with its photo as `sleeve` |
| `GET /public/items/{kind}/{slug}` | one public entry with its prose |
| `GET /public/items/book/{work slug}` | the work's speaking version, with `by` (authors; `slug` only when public), `versions` (each shown version, main first, with `anchor`), `contents` (`{title, slug?}`) and `alsoIn` (collections, `anchor` when not their work's speaker). A version's own slug is 404; a wanted book never shows |
| `GET /public/kinds/{kind}` | `{name, shown, untriaged}`, and `toRead` for books: how many works are on the reading list |
| `GET /public/kinds/{kind}/to-read` | `{items:[{fields, by, known?}]}` for a kind whose wants are a reading list (books), 404 for the rest. One row per work, newest decision first, then heading. `fields` hold only title, english_title, original_title and first_published; `by` is `{title, slug?}` with a slug only for an author who is public anyway; `known` is the work's page when another version shows |
| `GET /public/presentation` | axes, per-kind settings and tag titles |
