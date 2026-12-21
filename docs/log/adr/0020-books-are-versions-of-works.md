# 20. Books are versions of works

**Status:** accepted · 2026-12-22

## Context

ap reads mostly in Finnish and has read some books in more than one version:
in Finnish and in English, as audio, on stage. ap uses Goodreads and
StoryGraph, and might move to Hardcover. The log should not lean on any of
them, and a correction of an edition must never disturb a rating or a review.

## Decision

- ap logs the **version** they met, as a `book`. Each version is an entry of
  its own, with its own status, scores, prose and photo. A **work** ties its
  versions together and has the public page. Every book has exactly one work.
- The work has no status, rating or entry of its own. An average, and a
  rating for the work, were weighed and dropped. Only main versions are ranked,
  so ap is never asked to compare a work with itself.
- The **main version** speaks for its work: its title heads the page, and its
  cover, status, tier and place stand for the work in lists. It is the first
  version ap rates, else the oldest that shows. ap switches it by hand.
- No catalogue defines a work. Wikidata and Open Library were tried: Open
  Library keeps Finnish translations apart. The log's works are its own. Two
  works found to be one Wikidata work become one, and ap's "same" or
  "separate" holds.
- A collection is a book with its own work. ap lists the works it
  **contains**, by hand. A story ap read in the collection is a version marked
  **read in** it.
- **Authors** are items of their own kind, linked `by` and `with`, and keyed
  by Wikidata id, or by name until ap matches them. A rule sets an author's
  status from their books. An author shows once a book of theirs does, or
  when ap makes them public. With several names the main author is whom Finna
  or Wikidata gives as the writer. If neither settles it, the book is logged
  and listed under `/admin/books/unclear-authors` for ap to name.
- A **book site** is a reader: one small module turns its file into a neutral
  shape, and everything after is shared. StoryGraph's CSV is the first. A
  book is recognised by the exact row first, then by ISBN, then by title
  with a shared author, then as a swap of editions. A step counts only when
  exactly one book fits. Probable swaps and rows that fit several books are
  held back and reported.
- A version's **book edition** is **guessed** from the first import, which
  supplies the title and format and hides the rest, or **chosen** by ap. The
  newest word wins ([ADR 7](./0007-proposals-and-the-newest-word.md)); a
  re-import that repeats the old edition is not a change.
- A wanted book is an ordinary entry. It never shows in lists, ranks or
  counts. Wanted works are public as a **reading list** at `/log/book/to-read`.
- Titles come in three: the version's, the work's English one and its
  original, with the first year. A title equal to one already shown is
  left out. Films and series use the same lines.
- Lookups run after an import, an add, an edition change, a held-row answer,
  nightly at 4am, and by hand. Never while a page is served.

## Measured

Rehearsed with ap's real StoryGraph export of 75 books against Finna,
Wikidata and Open Library, in 50 seconds:

- English titles for 56 of 75, original titles for 60, first years for 56.
- 56 works matched to Wikidata, 44 of 51 authors, 46 Finna records.
- No two books were wrongly joined. 3 authors were unclear before the
  lookup; it settles some, and ap names the rest.
- Most misses are Finnish books that never had an English edition.

## Consequences

- Books show only when a version shows. Their public address is the work's,
  and a version is an anchor on it.
- Adding a book site means adding a reader.
- A newly public kind needs a site rebuild, and the Go service deploys
  before the site.
- Guessed details and unchecked catalogue titles are marked in admin until
  ap accepts them.
