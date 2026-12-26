import { z } from 'zod'
import { requiredEnv } from './env'
import { ITEMS_PER_CHUNK, LISTED_AT_MOST } from './paging'
import { isTimeSpent } from './present'
import {
  DEFAULT_OVERVIEW_COUNT,
  DEFAULT_VIEWS,
  FIELD_TYPES,
  FIELD_USES,
  STATUS_USES,
  OVERVIEW_PLACES,
  PLAYS_COUNTED,
  QUIETNESSES,
  READ_SORTS,
  SHAPES,
  WINDOWS,
  type GenreTree,
  type Timeline
} from './types'

export const LOG_CACHE_TAG = 'log'

export const EDITION_STANDINGS = ['default', 'other'] as const

export type EditionStanding = (typeof EDITION_STANDINGS)[number]

const scoresSchema = z
  .record(z.string())
  .nullish()
  .transform((scores) => scores ?? {})

const rankSchema = z
  .object({ place: z.number(), of: z.number() })
  .nullish()
  .transform((rank) => rank ?? undefined)

const playHistorySchema = z
  .object({
    plays: z.number(),
    firstHeard: z.string(),
    lastPlayed: z.string(),
    days: z
      .array(z.number())
      .nullish()
      .transform((days) => days ?? [])
  })
  .nullish()
  .transform((history) => history ?? undefined)

const partSchema = z.object({
  kind: z.string(),
  slug: z
    .string()
    .nullish()
    .transform((slug) => slug ?? undefined),
  fields: z
    .record(z.unknown())
    .nullish()
    .transform((fields) => fields ?? {}),
  scores: scoresSchema,
  playHistory: playHistorySchema
})

const partsSchema = z
  .object({
    title: z.string(),
    items: z.array(partSchema)
  })
  .nullish()
  .transform((parts) => parts ?? undefined)

const optionalText = z
  .string()
  .nullish()
  .transform((text) => text || undefined)

const wholeSchema = z.object({ kind: z.string(), slug: z.string(), title: z.string() })

const namedSchema = z.object({
  kind: z.string(),
  slug: optionalText,
  anchor: optionalText,
  title: z.string()
})

const takesSchema = z
  .array(z.object({ source: z.string(), values: z.record(z.unknown()), fetchedAt: z.string() }))
  .nullish()
  .transform((takes) => takes ?? [])

const sleeveSchema = z
  .object({ front: z.string().optional(), back: z.string().optional() })
  .nullish()
  .transform((sleeve) => sleeve ?? {})

const versionSchema = z.object({
  anchor: z.string(),
  fields: z
    .record(z.unknown())
    .nullish()
    .transform((fields) => fields ?? {}),
  status: z.string(),
  scores: scoresSchema,
  rank: rankSchema,
  blurb: z.string(),
  prose: z
    .string()
    .nullish()
    .transform((prose) => prose ?? ''),
  takes: takesSchema,
  sleeve: sleeveSchema
})

const contentSchema = z.object({ title: z.string(), slug: optionalText })

const pressingSchema = z.object({
  link: z.string(),
  format: z.string(),
  label: z.string().optional(),
  catalogueNumber: z.string().optional(),
  pressingYear: z.string().optional(),
  inCollectionSince: z.string().optional(),
  folder: z.string().optional()
})

const editionSchema = z.object({
  title: z.string(),
  year: z.string().optional(),
  tracks: z.number().optional(),
  link: z.string(),
  standing: z.enum(EDITION_STANDINGS).catch('other'),
  tracklist: z
    .array(partSchema)
    .nullish()
    .transform((tracklist) => tracklist ?? [])
})

const publicItemSchema = z.object({
  kind: z.string(),
  slug: z.string(),
  fields: z
    .record(z.unknown())
    .nullish()
    .transform((fields) => fields ?? {}),
  status: z.string(),
  scores: scoresSchema,
  rank: rankSchema,
  order: z
    .number()
    .nullish()
    .transform((order) => order ?? undefined),
  place: z
    .number()
    .nullish()
    .transform((place) => place ?? undefined),
  tags: z
    .array(z.string())
    .nullish()
    .transform((tags) => tags ?? []),
  blurb: z.string(),
  timeSpent: z
    .string()
    .nullish()
    .transform((value) => (isTimeSpent(value) ? value : undefined)),
  updatedAt: z.string(),
  prose: z
    .string()
    .nullish()
    .transform((prose) => prose ?? ''),
  proseWords: z
    .number()
    .nullish()
    .transform((words) => words ?? 0),
  takes: takesSchema,
  parts: partsSchema,
  pressings: z
    .array(pressingSchema)
    .nullish()
    .transform((pressings) => pressings ?? []),
  editions: z
    .array(editionSchema)
    .nullish()
    .transform((editions) => editions ?? []),
  sleeve: sleeveSchema,
  playHistory: playHistorySchema,
  partOf: wholeSchema.nullish().transform((whole) => whole ?? undefined)
})

const publicPageSchema = publicItemSchema.extend({
  by: z
    .array(namedSchema)
    .nullish()
    .transform((by) => by ?? []),
  versions: z
    .array(versionSchema)
    .nullish()
    .transform((versions) => versions ?? []),
  contents: z
    .array(contentSchema)
    .nullish()
    .transform((contents) => contents ?? []),
  alsoIn: z
    .array(namedSchema)
    .nullish()
    .transform((alsoIn) => alsoIn ?? []),
  works: z
    .array(
      z.object({
        kind: z.string(),
        title: z.string(),
        shown: z.number(),
        items: z.array(publicItemSchema)
      })
    )
    .nullish()
    .transform((works) => works ?? [])
})

const standingsSchema = z.array(z.object({ item: z.coerce.string(), plays: z.number() }))

const timelineSchema: z.ZodType<Timeline, z.ZodTypeDef, unknown> = z.object({
  months: z.array(
    z.object({ at: z.string(), quietness: z.enum(QUIETNESSES), top: standingsSchema })
  ),
  years: z.array(z.object({ year: z.string(), top: standingsSchema })),
  items: z.record(z.object({ slug: z.string(), title: z.string(), peak: z.string() }))
})

const genrePartSchema = z.object({
  plays: z.number(),
  artists: z.number(),
  top: z.array(z.coerce.string())
})

const genreTreeSchema: z.ZodType<GenreTree, z.ZodTypeDef, unknown> = z.object({
  plays: z.number(),
  genres: z.array(
    genrePartSchema.extend({
      name: z.string(),
      parent: z.string().optional(),
      itself: genrePartSchema.optional()
    })
  ),
  artists: z.record(
    z.object({ slug: z.string(), title: z.string(), picture: z.string().optional() })
  )
})

const publicKindSchema = z.object({
  name: z.string(),
  shown: z.number(),
  untriaged: z.number(),
  timeline: timelineSchema.optional().catch(undefined),
  genres: genreTreeSchema.optional().catch(undefined),
  toRead: z.number().catch(0)
})

const wantedBookSchema = z.object({
  fields: z
    .record(z.unknown())
    .nullish()
    .transform((fields) => fields ?? {}),
  by: z
    .array(z.object({ title: z.string(), slug: optionalText }))
    .nullish()
    .transform((by) => by ?? []),
  known: wholeSchema.nullish().transform((whole) => whole ?? undefined)
})

const readingListSchema = z.object({ items: z.array(wantedBookSchema) })

export type ListeningWant = 'listening' | 'none'

const KIND_QUERIES: Record<ListeningWant, string> = {
  listening: '?with=timeline,genres',
  none: ''
}

export type PublicItem = z.infer<typeof publicItemSchema>

export type PublicPage = z.infer<typeof publicPageSchema>

export type PublicWorks = PublicPage['works'][number]

export type PublicVersion = PublicPage['versions'][number]

export type WantedBook = z.infer<typeof wantedBookSchema>

export type PublicNamed = PublicPage['by'][number]

export type PublicContent = PublicPage['contents'][number]

export type PublicParts = NonNullable<PublicItem['parts']>

export type PlayHistory = NonNullable<PublicItem['playHistory']>

const NOT_FOUND = 404

const TIERED_AT_MOST = 500

const UNTIL_THE_LOG_SAYS_IT_CHANGED = false

const ANSWERS_WHILE_THE_LOG_RESTARTS = [502, 503, 504]

const ASK_AGAIN_AFTER_MS = 2_000

const ASKS_BEFORE_GIVING_UP = 2

const ANSWER_WITHIN_MS = 10_000

const askLog = (path: string) =>
  fetch(requiredEnv('LOG_API_URL') + path, {
    cache: 'force-cache',
    next: { tags: [LOG_CACHE_TAG], revalidate: UNTIL_THE_LOG_SAYS_IT_CHANGED }
  })

const pause = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms))

class LogTooSlow extends Error {}

const askLogBriefly = async (path: string) => {
  let timer: ReturnType<typeof setTimeout> | undefined
  const tooSlow = new Promise<never>((_, reject) => {
    timer = setTimeout(
      () => reject(new LogTooSlow(`log api ${path} took over ${ANSWER_WITHIN_MS} ms`)),
      ANSWER_WITHIN_MS
    )
  })
  try {
    return await Promise.race([askLog(path), tooSlow])
  } finally {
    clearTimeout(timer)
  }
}

const fetchPublic = async (path: string, asksLeft = ASKS_BEFORE_GIVING_UP): Promise<Response> => {
  const lastAsk = asksLeft <= 1
  try {
    const response = await askLogBriefly(path)
    if (lastAsk || !ANSWERS_WHILE_THE_LOG_RESTARTS.includes(response.status)) return response
  } catch (error) {
    if (lastAsk || error instanceof LogTooSlow) throw error
  }
  await pause(ASK_AGAIN_AFTER_MS)
  return fetchPublic(path, asksLeft - 1)
}

const failure = (response: Response) =>
  new Error(`log api ${response.url} answered ${response.status}`)

const divisionSchema = z.object({ key: z.string(), name: z.string() })

const presentationSchema = z.object({
  axes: z.array(
    z.object({
      key: z.string(),
      name: z.string(),
      divisions: z.array(divisionSchema),
      reading: z
        .object({
          sort: z.enum(READ_SORTS),
          source: z.string(),
          field: z.string(),
          floors: z.array(z.number())
        })
        .optional()
    })
  ),
  kinds: z.record(
    z.object({
      title: z
        .string()
        .nullish()
        .transform((title) => title ?? ''),
      description: z
        .string()
        .nullish()
        .transform((description) => description ?? ''),
      statusesShown: z.array(z.string()),
      axes: z.array(z.string()),
      defaultView: z.enum(DEFAULT_VIEWS).catch('auto'),
      axesWithoutTiers: z.array(z.string()).catch([]),
      axesWithoutColumns: z.array(z.string()).catch([]),
      axesWithoutRows: z.array(z.string()).catch([]),
      fieldUses: z.record(z.array(z.enum(FIELD_USES))).catch({}),
      statusUses: z.array(z.enum(STATUS_USES)).catch([...STATUS_USES]),
      fieldNames: z.record(z.string()).catch({}),
      overview: z
        .object({
          sort: z.string(),
          count: z.number(),
          place: z.enum(OVERVIEW_PLACES).catch('log-page')
        })
        .catch({ sort: '', count: DEFAULT_OVERVIEW_COUNT, place: 'log-page' }),
      listedFromPlays: z.number().catch(0),
      listedPlaysCounted: z.enum(PLAYS_COUNTED).catch('plays'),
      listening: z
        .object({ halfLifeDays: z.number(), bandFloors: z.array(z.number()) })
        .optional()
        .catch(undefined)
    })
  ),
  fields: z
    .record(
      z.array(
        z.object({
          key: z.string(),
          name: z.string(),
          type: z.enum(FIELD_TYPES).catch('url'),
          take: z.string().optional(),
          defaultUses: z.array(z.enum(FIELD_USES)),
          buckets: z.array(z.number()).optional()
        })
      )
    )
    .catch({}),
  pictures: z.record(z.array(z.object({ key: z.string(), shape: z.enum(SHAPES) }))).catch({}),
  tagTitles: z.record(z.string()),
  readables: z
    .array(
      z.object({ source: z.string(), field: z.string(), from: z.enum(['take', 'description']) })
    )
    .catch([]),
  kindOrder: z.array(z.string()).catch([]),
  bandWindows: z.array(z.enum(WINDOWS)).catch([])
})

const itemsAmong = async (kind: string, among: string, limit: number, offset: number) => {
  const response = await fetchPublic(
    `/public/items?${new URLSearchParams({
      kind,
      among,
      limit: String(limit),
      offset: String(offset)
    })}`
  )
  if (!response.ok) throw failure(response)
  return z.array(publicItemSchema).parse(await response.json())
}

export const logPublic = {
  presentation: async () => {
    const response = await fetchPublic('/public/presentation')
    if (!response.ok) throw failure(response)
    return presentationSchema.parse(await response.json())
  },
  kind: async (kind: string, wanted: ListeningWant = 'none') => {
    const response = await fetchPublic(
      `/public/kinds/${encodeURIComponent(kind)}${KIND_QUERIES[wanted]}`
    )
    if (!response.ok) throw failure(response)
    return publicKindSchema.parse(await response.json())
  },
  toRead: async (kind: string) => {
    const response = await fetchPublic(`/public/kinds/${encodeURIComponent(kind)}/to-read`)
    if (response.status === NOT_FOUND) return undefined
    if (!response.ok) throw failure(response)
    return readingListSchema.parse(await response.json()).items
  },
  items: (kind: string, page = 1) =>
    itemsAmong(kind, 'listed', LISTED_AT_MOST, (page - 1) * LISTED_AT_MOST),
  chunk: (kind: string, chunk: number) =>
    itemsAmong(kind, 'listed', ITEMS_PER_CHUNK, chunk * ITEMS_PER_CHUNK),
  tiered: async (kind: string) => {
    const tiered: PublicItem[] = []
    for (let offset = 0; ; offset += TIERED_AT_MOST) {
      const page = await itemsAmong(kind, 'tiered', TIERED_AT_MOST, offset)
      tiered.push(...page)
      if (page.length < TIERED_AT_MOST) return tiered
    }
  },
  item: async (kind: string, slug: string) => {
    const response = await fetchPublic(
      `/public/items/${encodeURIComponent(kind)}/${encodeURIComponent(slug)}`
    )
    if (response.status === NOT_FOUND) return undefined
    if (!response.ok) throw failure(response)
    return publicPageSchema.parse(await response.json())
  }
}
