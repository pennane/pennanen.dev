import type { TimeSpent } from './present'

export type Visibility = 'auto' | 'public' | 'private'

export type Division = { key: string; name: string }

export const READ_SORTS = ['outside', 'crowd', 'activity', 'band'] as const

export type AxisSort = 'own' | (typeof READ_SORTS)[number]

export type Reading = {
  sort: Exclude<AxisSort, 'own'>
  source: string
  field: string
  floors: number[]
}

export const TMDB_ID = 'tmdb_id'

export type TMDBType = 'movie' | 'tv'

export type TMDBLink = { tmdbType: TMDBType; tmdbId: number }

export const TMDB_TYPE_OF_SOURCE: Record<string, TMDBType> = { tmdb: 'movie', 'tmdb-tv': 'tv' }

export const tmdbPage = ({ tmdbType, tmdbId }: TMDBLink) =>
  `https://www.themoviedb.org/${tmdbType}/${tmdbId}`

export type ReadFrom = 'take' | 'description' | 'activity'

export type Readable = { source: string; field: string; from: ReadFrom }

export const READ_FROM_BY_SORT: Record<Reading['sort'], ReadFrom> = {
  outside: 'take',
  crowd: 'description',
  activity: 'activity',
  band: 'activity'
}

export type Axis = { key: string; name: string; divisions: Division[]; reading?: Reading }

export const sortOf = (axis: Axis): AxisSort => axis.reading?.sort ?? 'own'

export const DEFAULT_VIEWS = ['auto', 'tiers', 'list', 'timeline'] as const

export type DefaultView = (typeof DEFAULT_VIEWS)[number]

export const FIELD_USES = ['filter', 'column', 'page', 'row', 'byline'] as const

export type FieldUse = (typeof FIELD_USES)[number]

export const STATUS_USES = ['filter', 'column', 'page', 'row'] as const satisfies FieldUse[]

export type StatusUse = (typeof STATUS_USES)[number]

export const FIELD_TYPES = [
  'text',
  'int',
  'number',
  'partial-date',
  'url',
  'string-list',
  'external-id'
] as const

export type FieldType = (typeof FIELD_TYPES)[number]

export const DEFAULT_OVERVIEW_COUNT = 5

export type PublicField = {
  key: string
  name: string
  type: FieldType
  take?: string
  defaultUses: FieldUse[]
  buckets?: number[]
}

export const SHAPES = ['tall', 'wide', 'square'] as const

export type Shape = (typeof SHAPES)[number]

export type PictureField = { key: string; shape: Shape }

export type Picture = { url: string; shape: Shape }

export const OVERVIEW_PLACES = ['log-page', 'own-page', 'nowhere'] as const

export type OverviewPlace = (typeof OVERVIEW_PLACES)[number]

export const PLAYS_COUNTED = ['plays'] as const

export type PlaysCounted = (typeof PLAYS_COUNTED)[number]

export type Overview = { sort: string; count: number; place: OverviewPlace }

export const WINDOWS = ['last-90-days', 'in-total'] as const

export type Window = (typeof WINDOWS)[number]

export type ListeningSettings = { halfLifeDays: number; bandFloors: number[] }

export const QUIETNESSES = ['heard', 'quiet'] as const

export type Quietness = (typeof QUIETNESSES)[number]

export type TimelineStanding = { item: string; plays: number }

export type TimelineMonth = { at: string; quietness: Quietness; top: TimelineStanding[] }

export type TimelineYear = { year: string; top: TimelineStanding[] }

export type TimelineItem = { slug: string; title: string; peak: string }

export type Timeline = {
  months: TimelineMonth[]
  years: TimelineYear[]
  items: Record<string, TimelineItem>
}

export type GenrePart = { plays: number; artists: number; top: string[] }

export type Genre = GenrePart & { name: string; parent?: string; itself?: GenrePart }

export type GenreArtist = { slug: string; title: string; picture?: string }

export type GenreTree = {
  plays: number
  genres: Genre[]
  artists: Record<string, GenreArtist>
}

export type KindSettings = {
  title: string
  description: string
  statusesShown: string[]
  axes: string[]
  defaultView: DefaultView
  axesWithoutTiers: string[]
  axesWithoutColumns: string[]
  axesWithoutRows: string[]
  fieldUses: Record<string, FieldUse[]>
  statusUses: StatusUse[]
  fieldNames: Record<string, string>
  overview: Overview
  listedFromPlays: number
  listedPlaysCounted: PlaysCounted
  listening?: ListeningSettings
}

export type Presentation = {
  axes: Axis[]
  kinds: Record<string, KindSettings>
  fields: Record<string, PublicField[]>
  pictures: Record<string, PictureField[]>
  tagTitles: Record<string, string>
  readables: Readable[]
  kindOrder: string[]
  bandWindows: Window[]
}

export type Kind = {
  name: string
  statuses: string[]
  statusesToScore: string[]
  statusesShown: string[]
  rankedAxis: string
  axes: Axis[]
  fields: { name: string; type: string }[]
  takes: { source: string; privateFields: string[] }[]
  identitySource?: string
  unrankedOrder?: string
}

export type Take = { source: string; values: Record<string, unknown>; fetchedAt: string }

export type TakeView = Take & { hidden: string[] }

export type TakeFieldVisibility = 'shown' | 'hidden'

export const SET_BY_AP = 'ap'

export const DECIDED_BY_NOBODY = 'nobody'

export type ChoiceStanding = 'decides' | 'outvoted' | 'set-aside'

export type StatusChoice = { status: string; chosenAt: string; standing: ChoiceStanding }

export type StatusProposal = { rule: string; value: string; changedAt?: string }

export type Suggestion = { rule: string; subject: string; value: string }

export type Entry = {
  status: string
  statusDecidedBy: string
  statusChoice: StatusChoice | null
  statusProposals: StatusProposal[]
  visibility: Visibility
  blurb: string
  prose: string
  timeSpent?: TimeSpent
  scores: Record<string, string>
  readScores: Record<string, string>
  rank?: number
  tags: string[]
  tagsFromRules: Record<string, string>
  loggedBy: string
  updatedAt: string
}

export type ListedEntry = {
  id: number
  title: string
  cover?: string
  status: string
  visibility: Visibility
  scores: Record<string, string>
  rank?: number
  tags: string[]
}

export type FieldValue = { value: string | undefined; source: string | undefined }

export type Relation = { fromId: number; type: string; toId: number }

export const INHERITED_SOURCE_PREFIX = 'inherited:'

export type InheritedValue = { field: string; value: string; from: string }

export type ItemView = {
  id: number
  kind: string
  slug: string
  createdAt: string
  verdicts: { values: Record<string, unknown>; sourceOf: Record<string, string> }
  entry: Entry | null
  dismissedAt?: string
  suggestions: Suggestion[]
  takes: TakeView[]
  relations?: Relation[]
  sleeve?: Sleeve
  workSlug?: string
}

export const SLEEVE_SIDES = ['front', 'back'] as const

export type SleeveSide = (typeof SLEEVE_SIDES)[number]

export const SLEEVE_SIDES_OF: Partial<Record<string, readonly SleeveSide[]>> = {
  album: SLEEVE_SIDES,
  book: ['front'],
  author: ['front']
}

export type SleevePhoto = { original: string; display: string }

export type Sleeve = Partial<Record<SleeveSide, SleevePhoto>>

export type SleeveThumbs = Partial<Record<SleeveSide, string>>

export type ImageDestination = 'shown' | 'original'

export type WantedImage = { name: string; destination: ImageDestination }

export type PresignedImage = WantedImage & { url: string; contentType: string }

export type SleevePhotoNames = { original: string; display: string }

export type ItemLink = { title: string; href: string }

export type DismissalChange = 'dismissed' | 'kept'

export type EntryChange = {
  status?: string
  visibility?: Visibility
  blurb?: string
  prose?: string
  timeSpent?: TimeSpent | ''
  scores?: Record<string, string | null>
  addTags?: string[]
  removeTags?: string[]
  dismissal?: DismissalChange
}

export type IGDBResult = {
  igdbId: number
  name: string
  year?: string
  platforms: string[]
  poster?: string
  itemId?: number
}

export type TMDBResult = TMDBLink & {
  name: string
  year?: string
  poster?: string
  itemId?: number
}

export type SpotifyConnection = 'not-configured' | 'not-connected' | 'connected'

export type SyncState = 'never-ran' | 'running' | 'succeeded' | 'failed'

export type SpotifyHistoryRow = {
  ts: string
  ms_played: number
  master_metadata_track_name: string | null
  spotify_track_uri: string | null
}

export type SyncReport = {
  name: string
  state: SyncState
  startedAt?: string
  finishedAt?: string
  lastSucceededAt?: string
  counts: Record<string, number>
  problems: string[]
}

export const BOOK_FORMATS = ['print', 'e-book', 'audio', 'theatre'] as const

export type BookFormat = (typeof BOOK_FORMATS)[number]

export type EditionOrigin = 'finna' | 'open-library' | 'book-site' | 'typed' | 'confirmed'

export type BookEdition = {
  title: string
  translators?: string[]
  publisher?: string
  year?: string
  pages?: number
  isbn?: string
  format?: BookFormat
  language?: string
  chosenOn: EditionOrigin
}

export type EditionStanding = 'guessed' | 'chosen'

export type VersionStanding = 'main' | 'other'

export type BookVersion = {
  bookId: number
  title: string
  format?: BookFormat
  language?: string
  version: VersionStanding
}

export type BookContent = { workId: number; title: string; bookId?: number }

export type BookNamed = { bookId: number; title: string }

export type EditionPage = {
  standing: EditionStanding
  edition: BookEdition
  suggested?: BookEdition
  workId: number
  versions: BookVersion[]
  contents: BookContent[]
  readIn: BookNamed | null
  alsoIn: BookNamed[]
}

export const SHARED_TITLE_FIELDS = [
  'title',
  'english_title',
  'original_title',
  'first_published'
] as const

export type SharedTitleField = (typeof SHARED_TITLE_FIELDS)[number]

export type SharedTitles = Partial<Record<SharedTitleField, string>>

export type HeldReason = 'probable-swap' | 'fits-several'

export type Shelf = 'none' | 'want' | 'reading' | 'read' | 'dropped'

export type BookSaid = { title: string; isbn?: string; format?: BookFormat; authors: string[] }

export type HeldCandidate = {
  itemId: number
  title: string
  status: string
  dismissal: DismissalChange
  row?: BookSaid
  shown: BookSaid
}

export type HeldRow = {
  id: number
  reason: HeldReason
  title: string
  authors: string[]
  isbn?: string
  format?: BookFormat
  shelf: Shelf
  candidates: HeldCandidate[]
}

export type HeldDecision =
  { decision: 'same-entry'; itemId: number } | { decision: 'another-version' }

export type UnclearAuthors = { itemId: number; title: string; names: string[] }

export type CreditsSettledBy = 'import' | 'catalogue' | 'ap'

export type BookCredits = { main: string; with: string[]; settledBy: CreditsSettledBy }

export type UncheckedTitles = {
  workId: number
  itemId: number
  title: string
  authors: string[]
  englishTitle?: string
  originalTitle?: string
  firstYear?: string
}

export type BookFound = {
  ref: string
  title: string
  authors: string[]
  year?: string
  publisher?: string
  translators: string[]
  isbn?: string
  itemId?: number
}

export type Searched<R> = { results: R[]; problems: string[] }

export type TypedEdition = {
  title: string
  translators?: string[]
  publisher?: string
  year?: string
  pages?: number
  isbn?: string
  format?: BookFormat
  language?: string
}

export type TypedBook = TypedEdition & { author: string; with: string[] }

export type BookSource = { ref: string; author?: string } | { typed: TypedBook }

export type BookToAdd = BookSource & { sameWorkAs?: number }

export type BookArrival = 'added' | 'already-in-log'

export type AddedBook = { arrival: BookArrival; itemId: number }

export type EditionChoice = { confirm: 'suggested' } | { ref: string } | { typed: TypedEdition }

export type WorkDecision = { decision: 'same-work-as'; bookId: number } | { decision: 'separate' }

export type ContentChoice = { bookId: number } | { title: string }

export type Answered = { problems: string[] }
