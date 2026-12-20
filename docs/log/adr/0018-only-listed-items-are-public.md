# 18. Only listed items are public

**Status:** accepted · 2026-12-20

## Context

Music kinds log far more than they list: about 6,700 albums and 6,700
artists, of which some 400 albums and 1,400 artists are listed. The rest had
pages and an "all" listing beside the list. The pages were dead weight that
crawlers kept rebuilding at Vercel's expense, and the second listing doubled
every listing path, cache and chunk.

## Decision

- An item has a public page only when it is listed. Every other item, shown
  or not, answers not found.
- A kind has one public listing: its listed items. The "all" listing and the
  `every` and `every-tiered` reaches of the public items endpoint are gone.
  An old `/log/<kind>/every` address redirects to `/log/<kind>`.
- A reference to another item carries a link only when that item is listed:
  a track in a tracklist without one is named without a link, and a creator or
  album that is not listed is left out.
- An artist's works are only the listed ones.
- The listening timeline ranks only listed items.
- Search and filters on a listing read the whole list in chunks of 500 and
  keep reading until a chunk comes back short, so a count cached at another
  moment never hides items.

## Consequences

- Scoring an item or making it public lists it, and so gives it a page.
- A link to an item that falls off the list stops working.
