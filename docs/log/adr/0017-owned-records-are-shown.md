# 17. Owned records are shown

**Status:** accepted · 2026-12-19

## Context

A record ap owns matters, whether or not it was ever played. Discogs holds
ap's collection and is the truth about what is owned. The Spotify lists show
only what ap heard, so a shelf of records would stay out of the log.

## Decision

- A Discogs release is a **pressing**: an identity of an album, matched onto
  the album by artist and title. A copy ap owns is a take on that album,
  written from outside the log by the daily Discogs sync.
- Matches cross scripts: a release titled "Funky Stuff = ファンキー・スタッフ"
  matches on its whole title, else on any of its parallel titles, and an
  artist whose name finds nothing matches on its Discogs name variations
  written in another script, looked up once per artist, when together they
  find exactly one artist. Only Latin letters lose their accents.
- Go measures **copies** on an album, one per copy, and on an artist, the sum
  of its albums' copies. An item with `copies` of 1 or more is shown under
  visibility `auto` and is listed, whatever its status, heard share or band.
  Visibility `private` still hides it.
- Owning an album logs the album and its artist, untriaged, and nothing else.
- A copy gone from Discogs is gone from the log. The entry stays, with no
  copies, and is hidden again unless something else shows it.
- Only ap's own photos spin. A Discogs cover is a still cover, used only for
  albums that exist only on Discogs. Discogs' API terms forbid keeping its
  images, so a Discogs cover is linked from Discogs, never downloaded or
  stored: the release claim holds the cover's Discogs URL and the browser
  loads it from Discogs. Images ap stores never go through Vercel.
- The public album carries its pressings: link, format, label, catalogue
  number, pressing year, when the copy joined the collection and its Discogs
  folder. The month ap catalogued the collection (2021-05) is not shown as a
  date. The album page shows each copy's folder name, Uncategorized left out.
  Folders never decide anything.

## Sleeves

- ap's photos of a record's sleeve, front and back, are ap records on the
  album, set and removed in admin. They are ap's own, so unlike a Discogs
  cover they are stored, in the images bucket.
- The VPS stores and serves no image file. Images live only in R2, named by a
  hash of their content; the log keeps only the records that name them, such
  as an album's front and back. The browser uploads straight to the buckets
  with presigned URLs the log gives the admin, each naming its bucket, and
  the log does no image work.
- Two buckets. The public one, shown from its `r2.dev` address, holds only
  what pages show. The private one holds sleeve originals, which phone
  photos make carry GPS in their EXIF; it has no public access and nothing
  reads it back.
- Each photo is kept in two sizes: the original, in the private bucket, and a
  display size of 800 px turned upright, in the public one, made by the
  admin's browser (or by the import on ap's Mac) before the upload. The
  public album uses the display size. Redrawing through a canvas drops all
  metadata.
- Any other image shown as it is (prose images, covers) is public. The admin's
  browser redraws a JPEG through a canvas before uploading it, so it carries
  no EXIF. A PNG, WebP or GIF is uploaded as it is.
- An album with both photos shows a sleeve that turns, 10 s a turn, front and
  back as the two faces. An album with only a front shows it still. An album
  with neither shows its cover as before.
- Under reduced motion the sleeve never turns: the front is shown still and a
  click flips it to the back.
- `log import-sleeves <dir>` puts ap's old photos, named
  `<artist>_<title>_0.jpg` (front) and `_1.jpg` (back), on the owned albums
  they name, matched like Discogs releases. A file with no artist matches on
  title alone, only when exactly one album does. It runs on ap's Mac against
  the live log's admin API and the images bucket, never on the VPS. Running it
  again changes nothing: it checks the bucket before each upload and skips
  sides already set to the same names.
- `log move-images <dir>` runs once on the VPS to copy the old image
  directory into the public bucket. It verifies every copy by size, warns of
  any with a GPS location, and deletes nothing.

## Consequences

- A Discogs-only album folds into the Spotify album when one appears.
- A match between a pressing and an album that the rules miss is made by
  hand, once per album and source.
- The item endpoint carries pressings, lists do not.
