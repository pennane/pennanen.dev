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

export const FIELD_USES = ['filter', 'column', 'page', 'row'] as const

export type FieldUse = (typeof FIELD_USES)[number]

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

export const OVERVIEW_PLACES = ['log-page', 'own-page'] as const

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
  statusUses: FieldUse[]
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
}

export const SLEEVE_SIDES = ['front', 'back'] as const

export type SleeveSide = (typeof SLEEVE_SIDES)[number]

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
