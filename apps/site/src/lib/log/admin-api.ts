import { requiredEnv } from './env'
import { publicImageURL } from './images'
import type { DISMISSED } from './present'
import type {
  AddedBook,
  Answered,
  BookCredits,
  BookFound,
  BookToAdd,
  ContentChoice,
  EditionChoice,
  EditionPage,
  HeldDecision,
  HeldRow,
  Searched,
  UncheckedTitles,
  UnclearAuthors,
  WorkDecision,
  EntryChange,
  IGDBResult,
  TMDBLink,
  TMDBResult,
  TMDBType,
  ItemView,
  ListedEntry,
  Kind,
  Axis,
  KindSettings,
  Presentation,
  SpotifyConnection,
  SpotifyHistoryRow,
  SleeveSide,
  SyncReport,
  TakeFieldVisibility,
  PresignedImage,
  SleevePhotoNames,
  WantedImage
} from './types'

export class LogApiError extends Error {
  constructor(
    readonly status: number,
    message: string,
    readonly problems: string[]
  ) {
    super(message)
  }
}

type Answer<T> = { status: number; body: T }

const request = async <T>(path: string, init: RequestInit = {}): Promise<Answer<T>> => {
  const response = await fetch(requiredEnv('LOG_API_URL') + path, {
    ...init,
    cache: 'no-store',
    headers: {
      Authorization: `Bearer ${requiredEnv('LOG_ADMIN_TOKEN')}`,
      'Content-Type': 'application/json',
      ...init.headers
    }
  })
  if (!response.ok) {
    const body = (await response.json().catch(() => ({}))) as {
      error?: string
      problems?: string[]
    }
    throw new LogApiError(
      response.status,
      body.error ?? response.statusText,
      body.problems ?? []
    )
  }
  if (response.status === 204) return { status: response.status, body: undefined as T }
  return { status: response.status, body: (await response.json()) as T }
}

const call = async <T>(path: string, init: RequestInit = {}): Promise<T> =>
  (await request<T>(path, init)).body

const BOOK_CREATED = 201

const send = (method: string, body: unknown): RequestInit => ({
  method,
  body: JSON.stringify(body)
})

const withShownCovers = (entries: ListedEntry[]): ListedEntry[] =>
  entries.map((entry) => (entry.cover ? { ...entry, cover: publicImageURL(entry.cover) } : entry))

export const logAdmin = {
  kinds: () => call<Kind[]>('/admin/kinds'),
  settings: () => call<Presentation>('/admin/settings'),
  putAxes: (axes: Axis[]) => call<Axis[]>('/admin/settings/axes', send('PUT', axes)),
  putKindSettings: (kind: string, settings: KindSettings) =>
    call<KindSettings>(`/admin/settings/kinds/${encodeURIComponent(kind)}`, send('PUT', settings)),
  putTagTitles: (titles: Record<string, string>) =>
    call<Record<string, string>>('/admin/settings/tag-titles', send('PUT', titles)),
  putKindOrder: (order: string[]) =>
    call<string[]>('/admin/settings/kind-order', send('PUT', order)),
  items: (filter: Record<string, string>) =>
    call<ItemView[]>(`/admin/items?${new URLSearchParams(filter)}`),
  countItems: async (filter: Record<string, string>) =>
    (await call<{ count: number }>(`/admin/items/count?${new URLSearchParams(filter)}`)).count,
  entries: async (kind: string, dismissal?: typeof DISMISSED) =>
    withShownCovers(
      await call<ListedEntry[]>(
        `/admin/entries?${new URLSearchParams({ kind, ...(dismissal ? { dismissal } : {}) })}`
      )
    ),
  rankedEntries: async (kind: string) =>
    withShownCovers(
      await call<ListedEntry[]>(`/admin/entries?${new URLSearchParams({ kind, only: 'ranked' })}`)
    ),
  place: (itemId: number, division: string, index: number) =>
    call<void>(`/admin/items/${itemId}/place`, send('PUT', { division, index })),
  createItem: (kind: string, title: string) =>
    call<ItemView>('/admin/items', send('POST', { kind, title })),
  searchIGDB: (query: string) =>
    call<IGDBResult[]>(`/admin/igdb/search?${new URLSearchParams({ q: query })}`),
  addFromIGDB: (igdbId: number) =>
    call<ItemView>('/admin/items/from-igdb', send('POST', { igdbId })),
  matchIGDB: (itemId: number, igdbId: number) =>
    call<ItemView>(`/admin/items/${itemId}/igdb`, send('PUT', { igdbId })),
  searchTMDB: (tmdbType: TMDBType, query: string) =>
    call<TMDBResult[]>(`/admin/tmdb/search?${new URLSearchParams({ type: tmdbType, q: query })}`),
  addFromTMDB: (link: TMDBLink) => call<ItemView>('/admin/items/from-tmdb', send('POST', link)),
  matchTMDB: (itemId: number, link: TMDBLink) =>
    call<ItemView>(`/admin/items/${itemId}/tmdb`, send('PUT', link)),
  matchTMDBNone: (itemId: number) =>
    call<ItemView>(`/admin/items/${itemId}/tmdb/none`, { method: 'PUT' }),
  matchIGDBNone: (itemId: number) =>
    call<ItemView>(`/admin/items/${itemId}/igdb/none`, { method: 'PUT' }),
  item: (itemId: number) => call<ItemView>(`/admin/items/${itemId}`),
  presignImages: (images: WantedImage[]) =>
    call<PresignedImage[]>('/admin/images/presign', send('POST', { images })),
  changeEntry: (itemId: number, change: EntryChange) =>
    call<ItemView>(`/admin/items/${itemId}/entry`, send('PATCH', change)),
  setTakeFieldVisibility: (
    itemId: number,
    source: string,
    field: string,
    visibility: TakeFieldVisibility
  ) =>
    call<ItemView>(
      `/admin/items/${itemId}/takes/${encodeURIComponent(source)}/${encodeURIComponent(field)}`,
      send('PUT', { visibility })
    ),
  setSleevePhoto: (itemId: number, side: SleeveSide, photo: SleevePhotoNames) =>
    call<ItemView>(`/admin/items/${itemId}/sleeve/${side}`, send('PUT', photo)),
  removeSleevePhoto: (itemId: number, side: SleeveSide) =>
    call<ItemView>(`/admin/items/${itemId}/sleeve/${side}`, { method: 'DELETE' }),
  changeFields: (itemId: number, changes: Record<string, unknown>) =>
    call<ItemView>(`/admin/items/${itemId}/fields`, send('PATCH', changes)),
  changeEntries: (itemIds: number[], change: EntryChange) =>
    call<void>('/admin/entries/change', send('POST', { itemIds, change })),
  spotifyConnection: async () =>
    (await call<{ connection: SpotifyConnection }>('/admin/spotify')).connection,
  spotifyAuthorizeURL: async (redirectUri: string, state: string) =>
    (
      await call<{ url: string }>(
        `/admin/spotify/authorize?${new URLSearchParams({ redirect_uri: redirectUri, state })}`
      )
    ).url,
  connectSpotify: (code: string, redirectUri: string) =>
    call<void>('/admin/spotify/connect', send('POST', { code, redirectUri })),
  addSpotifyHistory: (rows: SpotifyHistoryRow[]) =>
    call<{ pending: number }>('/admin/spotify/history', send('POST', rows)),
  tagsInUse: () => call<string[]>('/admin/tags'),
  syncReports: () => call<SyncReport[]>('/admin/sync'),
  syncReport: (name: string) => call<SyncReport>(`/admin/sync/${name}`),
  startSync: (name: string) => call<SyncReport>(`/admin/sync/${name}`, { method: 'POST' }),
  importLetterboxdExport: (archive: ArrayBuffer) =>
    call<SyncReport>('/admin/letterboxd/export', {
      method: 'POST',
      body: archive,
      headers: { 'Content-Type': 'application/zip' }
    }),
  importBooks: (site: string, file: ArrayBuffer) =>
    call<SyncReport>(`/admin/books/import/${encodeURIComponent(site)}`, {
      method: 'POST',
      body: file,
      headers: { 'Content-Type': 'text/csv' }
    }),
  heldBooks: () => call<HeldRow[]>('/admin/books/held'),
  answerHeldBook: (heldId: number, decision: HeldDecision) =>
    call<Answered>(`/admin/books/held/${heldId}`, send('POST', decision)),
  unclearAuthors: () => call<UnclearAuthors[]>('/admin/books/unclear-authors'),
  setBookCredits: (bookId: number, main: string, coAuthors: string[]) =>
    call<BookCredits>(`/admin/books/${bookId}/credits`, send('PUT', { main, with: coAuthors })),
  uncheckedTitles: () => call<UncheckedTitles[]>('/admin/books/unchecked-titles'),
  acceptTitles: (workId: number) =>
    call<void>(`/admin/books/${workId}/titles/accept`, { method: 'POST' }),
  searchBooks: (query: string) =>
    call<Searched<BookFound>>(`/admin/books/search?${new URLSearchParams({ q: query })}`),
  addBook: async (book: BookToAdd): Promise<AddedBook> => {
    const { status, body } = await request<ItemView>('/admin/items/from-book', send('POST', book))
    return { arrival: status === BOOK_CREATED ? 'added' : 'already-in-log', itemId: body.id }
  },
  bookEdition: (bookId: number) => call<EditionPage>(`/admin/books/${bookId}/edition`),
  chooseBookEdition: (bookId: number, choice: EditionChoice) =>
    call<EditionPage>(`/admin/books/${bookId}/edition`, send('PUT', choice)),
  decideBookWork: (bookId: number, decision: WorkDecision) =>
    call<Answered>(`/admin/books/${bookId}/work`, send('PUT', decision)),
  makeMainVersion: (bookId: number) =>
    call<EditionPage>(`/admin/books/${bookId}/main`, { method: 'PUT' }),
  setBookContents: (bookId: number, contents: ContentChoice[]) =>
    call<EditionPage>(`/admin/books/${bookId}/contents`, send('PUT', contents)),
  setReadIn: (bookId: number, collectionId: number) =>
    call<EditionPage>(`/admin/books/${bookId}/read-in`, send('PUT', { bookId: collectionId })),
  clearReadIn: (bookId: number) =>
    call<EditionPage>(`/admin/books/${bookId}/read-in`, { method: 'DELETE' })
}
