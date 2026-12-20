# 2. Next renders, Go resolves

**Status:** accepted · 2026-11-15

## Context

pennanen.dev is a Next app on Vercel; the log's data lives on a small VPS
that may go down. Recording should be quick, often from a phone.

## Decision

- Admin lives at `/admin` in the Next app, installable as a PWA. Middleware
  guards it with a password and a signed HTTP-only cookie. Server actions
  call the VPS with a bearer token. The browser sends images straight to the
  images bucket with short-lived presigned URLs the admin asks the VPS for,
  because the site's functions can't take a 10 MB body and the VPS stores no
  images.
- Public pages `/log`, `/log/<kind>` and `/log/<kind>/<slug>` are ISR. They
  fetch unauthenticated public endpoints that return only what may show,
  already resolved for the page ([ADR 10](./0010-presentation-is-a-stored-projection.md)).
  They refresh once a week, Monday at 05:00 after the nightly syncs, when
  the VPS calls a Vercel revalidate hook with its own secret, or when ap
  presses publish in admin. Edits and syncs never refresh them: each
  refresh rebuilds every log page a visitor or crawler opens, about 27 ISR
  writes a page, and a daily refresh cost about 80K writes a day.
- Crawlers are asked to skip track, artist and album pages, and the
  sitemap leaves them out: they are most of the pages and the least worth
  finding, and every crawl of them after a refresh is a rebuild.
- Pictures use `next/image` with `unoptimized` and the source's own sizes.

## Consequences

- Visitors never depend on the VPS being up; they get the last cached page.
- Private data never reaches Next through the public endpoints.
- Next holds no presentation rules: it lays out and renders what it is given.
- The VPS serves no frontend and no images, only an API; an old image link on
  it redirects to the images bucket.
