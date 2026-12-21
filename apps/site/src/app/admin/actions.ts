'use server'

import { revalidateTag } from 'next/cache'
import { requireAdmin } from '../../lib/admin/require-admin'
import { LogApiError, logAdmin } from '../../lib/log/admin-api'
import { publicImageURL, storedImageURL } from '../../lib/log/images'
import { LOG_CACHE_TAG } from '../../lib/log/public-api'
import { itemPath, textField } from '../../lib/log/present'
import { BOOK_EXPORT_FIELD, LETTERBOXD_EXPORT_FIELD, STORYGRAPH } from '../../lib/log/syncs'
import type {
  AddedBook,
  Answered,
  BookCredits,
  BookFound,
  BookNamed,
  BookSource,
  BookToAdd,
  ContentChoice,
  EditionChoice,
  HeldDecision,
  Searched,
  SharedTitleField,
  SharedTitles,
  SyncReport,
  WorkDecision,
  Axis,
  EntryChange,
  FieldValue,
  InheritedValue,
  ItemLink,
  ItemView,
  KindSettings,
  SleevePhotoNames,
  WantedImage,
  SleeveSide,
  SleeveThumbs,
  SpotifyHistoryRow,
  TakeFieldVisibility,
  TMDBLink,
  TMDBType
} from '../../lib/log/types'
import {
  INHERITED_SOURCE_PREFIX,
  SHARED_TITLE_FIELDS,
  TMDB_ID,
  TMDB_TYPE_OF_SOURCE
} from '../../lib/log/types'
import type { BookSubject, EntrySubject } from './entries/Editor'

const LAST_PLAYED = 'last_played'
const BOOK = 'book'
export async function changeEntry(itemId: number, change: EntryChange) {
  await requireAdmin()
  await logAdmin.changeEntry(itemId, change)
}

export async function openEntry(itemId: number): Promise<EntrySubject> {
  await requireAdmin()
  return subjectOf(await logAdmin.item(itemId))
}

const tmdbLinkOf = (item: ItemView): TMDBLink | undefined => {
  const tmdbId = item.verdicts.values[TMDB_ID]
  const tmdbType = TMDB_TYPE_OF_SOURCE[item.verdicts.sourceOf[TMDB_ID] ?? '']
  return typeof tmdbId === 'number' && tmdbType ? { tmdbType, tmdbId } : undefined
}

const inheritedRelationOf = (source: string) =>
  source.startsWith(INHERITED_SOURCE_PREFIX)
    ? source.slice(INHERITED_SOURCE_PREFIX.length)
    : undefined

const nearestRelated = (item: ItemView, relation: string) =>
  (item.relations ?? [])
    .filter((r) => r.fromId === item.id && r.type === relation)
    .map((r) => r.toId)
    .sort((a, b) => a - b)[0]

const shownValue = (value: unknown) => (Array.isArray(value) ? value.join(', ') : String(value))

const relatedTitle = async (itemId: number | undefined, relation: string) => {
  if (itemId === undefined) return `its ${relation}`
  const related = await logAdmin.item(itemId)
  return textField(related.verdicts.values, 'title') ?? related.slug
}

const isSharedTitle = (field: string): field is SharedTitleField =>
  SHARED_TITLE_FIELDS.some((shared) => shared === field)

const shownElsewhereInTheEditor = (item: ItemView, field: string) =>
  item.kind === BOOK && isSharedTitle(field)

const inheritedOf = (item: ItemView): Promise<InheritedValue[]> =>
  Promise.all(
    Object.entries(item.verdicts.sourceOf).flatMap(([field, source]) => {
      const relation = inheritedRelationOf(source)
      if (!relation || shownElsewhereInTheEditor(item, field)) return []
      return [
        relatedTitle(nearestRelated(item, relation), relation).then((from) => ({
          field,
          value: shownValue(item.verdicts.values[field]),
          from
        }))
      ]
    })
  )

const coverOf = (item: ItemView) => {
  const cover = textField(item.verdicts.values, 'cover') ?? textField(item.verdicts.values, 'image')
  return cover && publicImageURL(cover)
}

const sleeveThumbsOf = ({ sleeve }: ItemView): SleeveThumbs => ({
  front: sleeve?.front && storedImageURL(sleeve.front.display),
  back: sleeve?.back && storedImageURL(sleeve.back.display)
})

export async function setSleevePhoto(itemId: number, side: SleeveSide, photo: SleevePhotoNames) {
  await requireAdmin()
  return sleeveThumbsOf(await logAdmin.setSleevePhoto(itemId, side, photo))
}

export async function removeSleevePhoto(itemId: number, side: SleeveSide) {
  await requireAdmin()
  return sleeveThumbsOf(await logAdmin.removeSleevePhoto(itemId, side))
}

const sharedTitlesOf = (item: ItemView): SharedTitles =>
  Object.fromEntries(
    SHARED_TITLE_FIELDS.flatMap((field) => {
      const value = textField(item.verdicts.values, field)
      return value === undefined ? [] : [[field, value]]
    })
  )

const bookSubjectOf = async (item: ItemView): Promise<BookSubject | undefined> =>
  item.kind === BOOK
    ? { page: await logAdmin.bookEdition(item.id), titles: sharedTitlesOf(item) }
    : undefined

const freshBook = async (bookId: number): Promise<BookSubject> => {
  const [page, item] = await Promise.all([logAdmin.bookEdition(bookId), logAdmin.item(bookId)])
  return { page, titles: sharedTitlesOf(item) }
}

const subjectOf = async (item: ItemView): Promise<EntrySubject> => {
  if (!item.entry) throw new Error(`item ${item.id} has no entry`)
  return {
    book: await bookSubjectOf(item),
    itemId: item.id,
    title: textField(item.verdicts.values, 'title') ?? item.slug,
    cover: coverOf(item),
    publicPath: `/log/${item.kind}/${item.slug}`,
    entry: item.entry,
    dismissedAt: item.dismissedAt,
    lastPlayed: lastPlayedOf(item),
    takes: item.takes,
    kind: item.kind,
    tmdb: tmdbLinkOf(item),
    inherited: await inheritedOf(item),
    sleeve: sleeveThumbsOf(item)
  }
}

export async function matchTMDB(itemId: number, link: TMDBLink) {
  await requireAdmin()
  return subjectOf(await logAdmin.matchTMDB(itemId, link))
}

export async function searchTMDB(tmdbType: TMDBType, query: string) {
  await requireAdmin()
  return logAdmin.searchTMDB(tmdbType, query)
}

export async function addFromTMDB(link: TMDBLink) {
  await requireAdmin()
  const item = await logAdmin.addFromTMDB(link)
  return item.id
}

export async function matchTMDBNone(itemId: number) {
  await requireAdmin()
  return subjectOf(await logAdmin.matchTMDBNone(itemId))
}

export async function setTakeFieldVisibility(
  itemId: number,
  source: string,
  field: string,
  visibility: TakeFieldVisibility
) {
  await requireAdmin()
  return (await logAdmin.setTakeFieldVisibility(itemId, source, field, visibility)).takes
}

const lastPlayedOf = (item: ItemView): FieldValue => ({
  value: textField(item.verdicts.values, LAST_PLAYED),
  source: item.verdicts.sourceOf[LAST_PLAYED]
})

export async function changeLastPlayed(itemId: number, date: string | null) {
  await requireAdmin()
  return lastPlayedOf(await logAdmin.changeFields(itemId, { [LAST_PLAYED]: date }))
}

export async function placeEntry(itemId: number, division: string, index: number) {
  await requireAdmin()
  await logAdmin.place(itemId, division, index)
}

export async function changeEntries(itemIds: number[], change: EntryChange) {
  await requireAdmin()
  await logAdmin.changeEntries(itemIds, change)
}

export async function presignImages(images: WantedImage[]) {
  await requireAdmin()
  return logAdmin.presignImages(images)
}

const ITEM_LINKS_SHOWN = 8

export async function findItemLinks(query: string): Promise<ItemLink[]> {
  await requireAdmin()
  const items = await logAdmin.items({ q: query })
  return items
    .filter((item) => item.entry)
    .slice(0, ITEM_LINKS_SHOWN)
    .map((item) => ({
      title: textField(item.verdicts.values, 'title') ?? item.slug,
      href: itemPath(item)
    }))
}

export async function searchIGDB(query: string) {
  await requireAdmin()
  return logAdmin.searchIGDB(query)
}

export async function addFromIGDB(igdbId: number) {
  await requireAdmin()
  const item = await logAdmin.addFromIGDB(igdbId)
  return item.id
}

export async function addByTitle(kind: string, title: string) {
  await requireAdmin()
  const item = await logAdmin.createItem(kind, title)
  return item.id
}

export async function matchIGDB(itemId: number, igdbId: number) {
  await requireAdmin()
  await logAdmin.matchIGDB(itemId, igdbId)
}

export async function matchIGDBNone(itemId: number) {
  await requireAdmin()
  await logAdmin.matchIGDBNone(itemId)
}

export async function syncStatus(name: string) {
  await requireAdmin()
  return logAdmin.syncReport(name)
}

export async function startSync(name: string) {
  await requireAdmin()
  return logAdmin.startSync(name)
}

export async function addSpotifyHistory(rows: SpotifyHistoryRow[]) {
  await requireAdmin()
  return logAdmin.addSpotifyHistory(rows)
}

export async function importLetterboxdExport(form: FormData) {
  await requireAdmin()
  const archive = form.get(LETTERBOXD_EXPORT_FIELD)
  if (!(archive instanceof File)) throw new Error('no export file was sent')
  return logAdmin.importLetterboxdExport(await archive.arrayBuffer())
}

export type Saved<T> = { saved: T } | { refused: string; problems: string[] }

const refusedByTheLog = async <T>(save: () => Promise<T>): Promise<Saved<T>> => {
  try {
    return { saved: await save() }
  } catch (error) {
    if (error instanceof LogApiError) return { refused: error.message, problems: error.problems }
    throw error
  }
}

export type BooksWaiting = { held: number; unclear: number; unchecked: number }

export type BookImport = { report: SyncReport; waiting: BooksWaiting }

const booksWaiting = async (): Promise<BooksWaiting> => {
  const [held, unclear, unchecked] = await Promise.all([
    logAdmin.heldBooks(),
    logAdmin.unclearAuthors(),
    logAdmin.uncheckedTitles()
  ])
  return { held: held.length, unclear: unclear.length, unchecked: unchecked.length }
}

export async function importStoryGraphExport(form: FormData) {
  await requireAdmin()
  const file = form.get(BOOK_EXPORT_FIELD)
  if (!(file instanceof File)) throw new Error('no export file was sent')
  return refusedByTheLog<BookImport>(async () => {
    const report = await logAdmin.importBooks(STORYGRAPH, await file.arrayBuffer())
    return { report, waiting: await booksWaiting() }
  })
}

export async function answerHeldBook(heldId: number, decision: HeldDecision) {
  await requireAdmin()
  return refusedByTheLog(() => logAdmin.answerHeldBook(heldId, decision))
}

export async function nameMainAuthor(bookId: number, main: string) {
  await requireAdmin()
  return refusedByTheLog<BookCredits>(() => logAdmin.setBookCredits(bookId, main, []))
}

export async function acceptTitles(workId: number) {
  await requireAdmin()
  return refusedByTheLog(() => logAdmin.acceptTitles(workId))
}

export async function searchBooks(query: string): Promise<Searched<BookFound>> {
  await requireAdmin()
  const searched = await refusedByTheLog(() => logAdmin.searchBooks(query))
  return 'saved' in searched
    ? searched.saved
    : { results: [], problems: [searched.refused, ...searched.problems] }
}

export async function addBook(book: BookToAdd) {
  await requireAdmin()
  return refusedByTheLog<AddedBook>(() => logAdmin.addBook(book))
}

export type VersionAdded = { added: AddedBook; book: BookSubject }

export async function joinThisWork(bookId: number, otherId: number) {
  await requireAdmin()
  return refusedByTheLog<WorkDecided>(async () => ({
    ...(await logAdmin.decideBookWork(otherId, { decision: 'same-work-as', bookId })),
    book: await freshBook(bookId)
  }))
}

export async function addBookVersion(bookId: number, source: BookSource) {
  await requireAdmin()
  return refusedByTheLog<VersionAdded>(async () => ({
    added: await logAdmin.addBook({ ...source, sameWorkAs: bookId }),
    book: await freshBook(bookId)
  }))
}

export async function chooseBookEdition(bookId: number, choice: EditionChoice) {
  await requireAdmin()
  return refusedByTheLog(() => logAdmin.chooseBookEdition(bookId, choice))
}

export type WorkDecided = Answered & { book: BookSubject }

export async function decideBookWork(bookId: number, decision: WorkDecision) {
  await requireAdmin()
  return refusedByTheLog<WorkDecided>(async () => ({
    ...(await logAdmin.decideBookWork(bookId, decision)),
    book: await freshBook(bookId)
  }))
}

export async function makeMainVersion(bookId: number) {
  await requireAdmin()
  return refusedByTheLog(() => logAdmin.makeMainVersion(bookId))
}

export async function setBookContents(bookId: number, contents: ContentChoice[]) {
  await requireAdmin()
  return refusedByTheLog(() => logAdmin.setBookContents(bookId, contents))
}

export async function setReadIn(bookId: number, collectionId: number) {
  await requireAdmin()
  return refusedByTheLog(() => logAdmin.setReadIn(bookId, collectionId))
}

export async function clearReadIn(bookId: number) {
  await requireAdmin()
  return refusedByTheLog(() => logAdmin.clearReadIn(bookId))
}

export async function changeSharedTitles(
  bookId: number,
  changes: Partial<Record<SharedTitleField, string | null>>
) {
  await requireAdmin()
  return refusedByTheLog(async () => sharedTitlesOf(await logAdmin.changeFields(bookId, changes)))
}

const BOOKS_FOUND_SHOWN = 8

export async function findBooks(query: string) {
  await requireAdmin()
  return refusedByTheLog<BookNamed[]>(async () =>
    (await logAdmin.items({ kind: BOOK, q: query })).slice(0, BOOKS_FOUND_SHOWN).map((item) => ({
      bookId: item.id,
      title: textField(item.verdicts.values, 'title') ?? item.slug
    }))
  )
}

export async function saveAxes(axes: Axis[]) {
  await requireAdmin()
  return refusedByTheLog(() => logAdmin.putAxes(axes))
}

export async function saveKindSettings(kind: string, settings: KindSettings) {
  await requireAdmin()
  return refusedByTheLog(() => logAdmin.putKindSettings(kind, settings))
}

export async function saveTagTitles(titles: Record<string, string>) {
  await requireAdmin()
  return refusedByTheLog(() => logAdmin.putTagTitles(titles))
}

export async function saveKindOrder(order: string[]) {
  await requireAdmin()
  return refusedByTheLog(() => logAdmin.putKindOrder(order))
}

export async function publishLog() {
  await requireAdmin()
  revalidateTag(LOG_CACHE_TAG)
}
