import {
  byRank,
  byTitle,
  fieldName,
  formatNumber,
  PRESTIGE,
  statusLabel,
  tagLabel,
  tagWithAncestors,
  type FieldValue,
  type ListedItem
} from '../../../../lib/log/present'
import type {
  Axis,
  DefaultView,
  GenreTree,
  KindSettings,
  PublicField,
  Reading,
  Timeline
} from '../../../../lib/log/types'
import type { Scope } from './everyItem'
import { byRangeStart, holdsNumber, isNumberChoice, rangeLabel, rangeValue } from './numberRange'

export const MODES = ['tiers', 'list', 'timeline', 'genres'] as const

export type Mode = (typeof MODES)[number]

export type Direction = 'forward' | 'reverse'

export type Sort = { by: string; direction: Direction }

export type View = {
  mode: Mode
  axis: string
  sort: Sort
  query: string
  chosen: Record<string, string[]>
}

type ReadableParams = { get: (name: string) => string | null }

const PARAMS = { mode: 'view', axis: 'axis', sort: 'sort', direction: 'order', query: 'q' }

export const VIEW_PARAMS = Object.values(PARAMS)

const REVERSED = 'reverse'

const VALUE_SEPARATOR = ','

export const RANK_SORT = 'rank'

export type ViewDefaults = {
  tiers: Axis[]
  facets: Facet[]
  modes: Mode[]
  mode: Mode
  sort: Sort
}

const isOffered = (modes: Mode[], text: string | null): text is Mode =>
  modes.some((mode) => mode === text)

const readValueOf = (reading: Reading, item: ListedItem) => {
  const value = item.values[`${reading.source}.${reading.field}`]
  return typeof value === 'number' ? value : Number.NEGATIVE_INFINITY
}

const byReadValue = (reading: Reading) => (a: ListedItem, b: ListedItem) =>
  readValueOf(reading, b) - readValueOf(reading, a) || byTitle(a, b)

export const rankedFirst = (axis: Axis) => {
  if (axis.key === PRESTIGE) return byRank
  return axis.reading ? byReadValue(axis.reading) : byTitle
}

export const divisionIndex = (axis: Axis, item: ListedItem) => {
  const at = axis.divisions.findIndex((division) => division.key === item.scores[axis.key])
  return at === -1 ? undefined : at
}

export const tierAxes = (axes: Axis[], settings: KindSettings | undefined) =>
  axes.filter((axis) => !settings?.axesWithoutTiers.includes(axis.key))

export const columnAxes = (axes: Axis[], settings: KindSettings | undefined) =>
  axes.filter((axis) => !settings?.axesWithoutColumns.includes(axis.key))

export type Listened = { timeline?: Timeline; genres?: GenreTree }

const OFFERED: Record<Mode, (tiers: Axis[], listened: Listened) => boolean> = {
  tiers: (tiers) => tiers.length > 0,
  list: () => true,
  timeline: (_, listened) => listened.timeline !== undefined,
  genres: (_, listened) => (listened.genres?.genres.length ?? 0) > 0
}

export const modesOffered = (tiers: Axis[], listened: Listened): Mode[] =>
  MODES.filter((mode) => OFFERED[mode](tiers, listened))

export const defaultModeFor = (
  items: ListedItem[],
  axes: Axis[],
  chosen: DefaultView | undefined,
  modes: Mode[]
): Mode => {
  if (chosen === 'timeline' && modes.includes('timeline')) return 'timeline'
  if (axes.length === 0) return 'list'
  if (chosen === 'tiers' || chosen === 'list') return chosen
  return items.some((item) => axes.some((axis) => item.scores[axis.key])) ? 'tiers' : 'list'
}

export type Facet = {
  key: string
  name: string
  valuesOf: (item: ListedItem) => string[]
  labelOf: (value: string) => string
  order: (a: Counted, b: Counted) => number
  accepts: (value: string) => boolean
  holds?: (item: ListedItem, value: string) => boolean
}

export type Counted = { value: string; count: number }

const anyValue = () => true

const alphabetical = (a: string, b: string) => a.localeCompare(b)

const byValue = (compare: (a: string, b: string) => number) => (a: Counted, b: Counted) =>
  compare(a.value, b.value)

const mostUsed = (a: Counted, b: Counted) => b.count - a.count || alphabetical(a.value, b.value)

const numberIn = (value: FieldValue | undefined) => (typeof value === 'number' ? value : undefined)

const textIn = (value: FieldValue | undefined) => (typeof value === 'string' ? value : undefined)

const listIn = (value: FieldValue | undefined): string[] =>
  Array.isArray(value) ? value : typeof value === 'string' ? [value] : []

const YEARS_LISTED_WITHIN_DECADES = 2

const yearOf = (date: string | undefined) => Number(date?.slice(0, 4)) || undefined

const decadeOf = (year: number) => `${Math.floor(year / 10) * 10}s`

const dateFacet = (field: PublicField, name: string, items: ListedItem[]): Facet => {
  const years = items.flatMap((item) => yearOf(textIn(item.values[field.key])) ?? [])
  const byYear = new Set(years.map(decadeOf)).size <= YEARS_LISTED_WITHIN_DECADES
  return {
    key: field.key,
    name,
    valuesOf: (item) => {
      const year = yearOf(textIn(item.values[field.key]))
      if (!year) return []
      return [byYear ? String(year) : decadeOf(year)]
    },
    holds: (item, value) => {
      const year = yearOf(textIn(item.values[field.key]))
      return year !== undefined && [String(year), decadeOf(year)].includes(value)
    },
    labelOf: (value) => value,
    order: byValue(alphabetical),
    accepts: anyValue
  }
}

const DISTINCT_NUMBERS_LISTED = 12

const BAND_QUANTILES = [0.25, 0.5, 0.75]

const SIGNIFICANT_DIGITS = 2

const rounded = (n: number) => Number(n.toPrecision(SIGNIFICANT_DIGITS))

const numberFacet = (field: PublicField, name: string, items: ListedItem[]): Facet => {
  const numbers = items
    .flatMap((item) => numberIn(item.values[field.key]) ?? [])
    .toSorted((a, b) => a - b)
  const eachListed = new Set(numbers).size <= DISTINCT_NUMBERS_LISTED
  const bounds = eachListed
    ? []
    : [...new Set(BAND_QUANTILES.map((q) => rounded(numbers[Math.floor(q * numbers.length)])))]
  const valueOf = (n: number) => {
    if (eachListed) return String(n)
    const at = bounds.findIndex((bound) => n < bound)
    return rangeValue(bounds, at === -1 ? bounds.length : at)
  }
  return {
    key: field.key,
    name,
    valuesOf: (item) => {
      const n = numberIn(item.values[field.key])
      return n === undefined ? [] : [valueOf(n)]
    },
    holds: (item, value) => {
      const n = numberIn(item.values[field.key])
      return n !== undefined && holdsNumber(value, n)
    },
    labelOf: (value) => rangeLabel(value, (n) => formatNumber(field, n)),
    order: byValue(byRangeStart),
    accepts: isNumberChoice
  }
}

type Bucket = { key: string; label: string; holds: (n: number) => boolean }

const lastBucket = (least: number): Bucket => ({
  key: `${least}-`,
  label: `${least} +`,
  holds: (n) => n >= least
})

const boundedBucket = (least: number, next: number): Bucket => {
  const most = next - 1
  return {
    key: `${least}-${most}`,
    label: least === most ? String(least) : `${least}–${most}`,
    holds: (n) => n >= least && n < next
  }
}

const bucketsOf = (floors: number[]): Bucket[] =>
  floors.map((least, at) =>
    at === floors.length - 1 ? lastBucket(least) : boundedBucket(least, floors[at + 1])
  )

const ONLY_BUCKET_LABELS: Record<string, string> = { copies: 'on vinyl' }

const labelledBuckets = (field: PublicField, floors: number[]): Bucket[] => {
  const label = ONLY_BUCKET_LABELS[field.key]
  const buckets = bucketsOf(floors)
  return label && buckets.length === 1 ? buckets.map((bucket) => ({ ...bucket, label })) : buckets
}

const bucketFacet = (field: PublicField, name: string, floors: number[]): Facet => {
  const buckets = labelledBuckets(field, floors)
  const keys = buckets.map((bucket) => bucket.key)
  return {
    key: field.key,
    name,
    valuesOf: (item) => {
      const n = numberIn(item.values[field.key])
      const bucket = n === undefined ? undefined : buckets.find((b) => b.holds(n))
      return bucket ? [bucket.key] : []
    },
    labelOf: (value) => buckets.find((bucket) => bucket.key === value)?.label ?? value,
    order: byValue((a, b) => keys.indexOf(a) - keys.indexOf(b)),
    accepts: (value) => keys.includes(value)
  }
}

const valuesFacet = (field: PublicField, name: string): Facet => ({
  key: field.key,
  name,
  valuesOf: (item) => listIn(item.values[field.key]),
  labelOf: (value) => value,
  order: mostUsed,
  accepts: anyValue
})

const fieldFacet = (
  field: PublicField,
  settings: KindSettings | undefined,
  items: ListedItem[]
): Facet[] => {
  const name = fieldName(settings, field)
  switch (field.type) {
    case 'partial-date':
      return [dateFacet(field, name, items)]
    case 'int':
    case 'number':
      return [
        field.buckets?.length
          ? bucketFacet(field, name, field.buckets)
          : numberFacet(field, name, items)
      ]
    case 'text':
    case 'string-list':
      return [valuesFacet(field, name)]
    default:
      return []
  }
}

const HAS_VISIONS = '+visions'

const SCORE_PREFIX = 'score-'

export const axisKey = (axis: Axis) => SCORE_PREFIX + axis.key

export const facetsFor = ({
  axes,
  statuses,
  tagTitle,
  fields,
  settings,
  items
}: {
  axes: Axis[]
  statuses: string[]
  tagTitle: (tag: string) => string | undefined
  fields: PublicField[]
  settings: KindSettings | undefined
  items: ListedItem[]
}): Facet[] => [
  {
    key: 'status',
    name: 'status',
    valuesOf: (item) => [item.status],
    labelOf: statusLabel,
    order: byValue((a, b) => statuses.indexOf(a) - statuses.indexOf(b) || alphabetical(a, b)),
    accepts: anyValue
  },
  ...axes.map((axis) => ({
    key: axisKey(axis),
    name: axis.name,
    valuesOf: (item: ListedItem) => (item.scores[axis.key] ? [item.scores[axis.key]] : []),
    labelOf: (value: string) => axis.divisions.find((d) => d.key === value)?.name ?? value,
    order: byValue(
      (a, b) =>
        axis.divisions.findIndex((d) => d.key === a) - axis.divisions.findIndex((d) => d.key === b)
    ),
    accepts: anyValue
  })),
  ...fields.flatMap((field) => fieldFacet(field, settings, items)),
  {
    key: 'tag',
    name: 'tag',
    valuesOf: (item) => [
      ...(item.proseWords > 0 ? [HAS_VISIONS] : []),
      ...new Set(item.tags.flatMap(tagWithAncestors))
    ],
    labelOf: (value) =>
      value === HAS_VISIONS ? 'has visions' : (tagTitle(value) ?? tagLabel(value)),
    order: (a, b) =>
      Number(b.value === HAS_VISIONS) - Number(a.value === HAS_VISIONS) || mostUsed(a, b),
    accepts: anyValue
  }
]

export const valuesIn = (facet: Facet, items: ListedItem[]) => {
  const counts = new Map<string, number>()
  for (const item of items) {
    for (const value of facet.valuesOf(item)) counts.set(value, (counts.get(value) ?? 0) + 1)
  }
  return [...counts].map(([value, count]) => ({ value, count })).sort(facet.order)
}

export const splitsItems = (facet: Facet, items: ListedItem[]) => {
  const values = valuesIn(facet, items)
  return values.length > 1 || (values.length === 1 && values[0].count < items.length)
}

const defaultAxis = (defaults: ViewDefaults) => defaults.tiers[0]?.key ?? PRESTIGE

export const parseView = (params: ReadableParams, defaults: ViewDefaults): View => {
  const mode = params.get(PARAMS.mode)
  const axis = params.get(PARAMS.axis)
  const sort = params.get(PARAMS.sort)
  return {
    mode: isOffered(defaults.modes, mode) ? mode : defaults.mode,
    axis: defaults.tiers.some((a) => a.key === axis) && axis ? axis : defaultAxis(defaults),
    sort: sort
      ? {
          by: sort,
          direction: params.get(PARAMS.direction) === REVERSED ? 'reverse' : 'forward'
        }
      : defaults.sort,
    query: params.get(PARAMS.query) ?? '',
    chosen: Object.fromEntries(
      defaults.facets.flatMap((facet) => {
        const values =
          params.get(facet.key)?.split(VALUE_SEPARATOR).filter(Boolean).filter(facet.accepts) ?? []
        return values.length > 0 ? [[facet.key, values]] : []
      })
    )
  }
}

const PARAMS_WITHIN_PAGE = new Set([PARAMS.mode, PARAMS.axis])

export const scopeOf = (params: { keys: () => Iterable<string> }, mode: Mode): Scope =>
  mode === 'list' && [...params.keys()].some((key) => !PARAMS_WITHIN_PAGE.has(key))
    ? 'every'
    : 'page'

const SAME = JSON.stringify

export const listsTheSame = (a: View, b: View) =>
  a.query === b.query && SAME(a.sort) === SAME(b.sort) && SAME(a.chosen) === SAME(b.chosen)

export const searchFor = (view: View, defaults: ViewDefaults) => {
  const query = new URLSearchParams()
  if (view.mode !== defaults.mode) query.set(PARAMS.mode, view.mode)
  if (view.axis !== defaultAxis(defaults)) query.set(PARAMS.axis, view.axis)
  if (view.sort.by !== defaults.sort.by || view.sort.direction !== defaults.sort.direction) {
    query.set(PARAMS.sort, view.sort.by)
    if (view.sort.direction === 'reverse') query.set(PARAMS.direction, REVERSED)
  }
  if (view.query) query.set(PARAMS.query, view.query)
  for (const [key, values] of Object.entries(view.chosen)) {
    if (values.length > 0) query.set(key, values.join(VALUE_SEPARATOR))
  }
  const search = query.toString()
  return search ? `?${search}` : ''
}

const SEARCHED_TYPES = new Set(['text', 'string-list'])

export const searchedFields = (fields: PublicField[]) =>
  fields.filter((field) => SEARCHED_TYPES.has(field.type))

const matchesQuery = (query: string, searched: PublicField[]) => {
  const needle = query.trim().toLowerCase()
  return (item: ListedItem) =>
    !needle ||
    item.title.toLowerCase().includes(needle) ||
    item.titles.some((title) => title.toLowerCase().includes(needle)) ||
    searched.some((field) =>
      listIn(item.values[field.key]).some((value) => value.toLowerCase().includes(needle))
    )
}

const matchesFacet = (facet: Facet, chosen: string[] | undefined) => (item: ListedItem) =>
  !chosen ||
  chosen.length === 0 ||
  chosen.some((value) => facet.holds?.(item, value) ?? facet.valuesOf(item).includes(value))

export const filterItems = (
  items: ListedItem[],
  view: View,
  facets: Facet[],
  searched: PublicField[],
  except?: string
) =>
  items
    .filter(matchesQuery(view.query, searched))
    .filter((item) =>
      facets.every(
        (facet) => facet.key === except || matchesFacet(facet, view.chosen[facet.key])(item)
      )
    )

type Comparable = string | number

export type Column = {
  key: string
  name: string
  valueOf: (item: ListedItem) => Comparable | undefined
  within?: (a: ListedItem, b: ListedItem) => number
  order: 'ascending' | 'descending'
  field?: PublicField
}

const compareValues = (a: Comparable, b: Comparable) =>
  typeof a === 'number' && typeof b === 'number' ? a - b : String(a).localeCompare(String(b))

const SORTED_TYPES = new Set(['partial-date', 'number', 'int', 'text', 'string-list'])

const fieldColumn = (field: PublicField, settings: KindSettings | undefined): Column => ({
  key: field.key,
  name: fieldName(settings, field),
  valueOf: (item) => {
    const value = item.values[field.key]
    return Array.isArray(value) ? value.join(', ') || undefined : value
  },
  order: field.type === 'text' || field.type === 'string-list' ? 'ascending' : 'descending',
  field
})

export const sortsFor = (
  axes: Axis[],
  fields: PublicField[],
  settings: KindSettings | undefined
): Column[] => [
  {
    key: RANK_SORT,
    name: '#',
    valueOf: (item) => item.order ?? item.rank?.place,
    order: 'ascending'
  },
  { key: 'title', name: 'title', valueOf: (item) => item.title, order: 'ascending' },
  ...axes.map((axis): Column => ({
    key: axisKey(axis),
    name: axis.name,
    valueOf: (item) => divisionIndex(axis, item),
    order: 'ascending',
    within: axis.reading ? byReading(axis.reading) : undefined
  })),
  { key: 'status', name: 'status', valueOf: (item) => item.status, order: 'ascending' },
  ...fields
    .filter((field) => SORTED_TYPES.has(field.type))
    .map((field) => fieldColumn(field, settings))
]

const readingOf = (reading: Reading, item: ListedItem) => {
  const value = item.values[reading.field]
  return typeof value === 'number' ? value : Number.NEGATIVE_INFINITY
}

const byReading = (reading: Reading) => (a: ListedItem, b: ListedItem) =>
  readingOf(reading, b) - readingOf(reading, a)

const byListOrder = (a: ListedItem, b: ListedItem) =>
  (a.order ?? Number.MAX_SAFE_INTEGER) - (b.order ?? Number.MAX_SAFE_INTEGER) || byRank(a, b)

const SIGNS = { ascending: 1, descending: -1 }

const DIRECTION_SIGNS = { forward: 1, reverse: -1 }

export const sortItems = (items: ListedItem[], sort: Sort, columns: Column[]) => {
  const column = columns.find((c) => c.key === sort.by) ?? columns[0]
  const sign = SIGNS[column.order] * DIRECTION_SIGNS[sort.direction]
  return items.toSorted((a, b) => {
    const va = column.valueOf(a)
    const vb = column.valueOf(b)
    if (va === undefined || vb === undefined) {
      return Number(va === undefined) - Number(vb === undefined) || byListOrder(a, b)
    }
    return sign * compareValues(va, vb) || column.within?.(a, b) || byListOrder(a, b)
  })
}

export const AUTO_SORT = ''

const ENOUGH_VALUES = 0.5

const OVERVIEW_CANDIDATE_TYPES = ['number', 'int', 'partial-date']

export const overviewSort = (
  items: ListedItem[],
  axes: Axis[],
  sorts: Column[],
  settings: KindSettings | undefined
): Column => {
  const chosen = settings?.overview.sort ?? AUTO_SORT
  const found = sorts.find((sort) => sort.key === chosen)
  if (chosen !== AUTO_SORT && found) return found
  const rank = sorts.find((sort) => sort.key === RANK_SORT)!
  if (items.some((item) => item.rank || item.order)) return rank
  const hasEnough = (sort: Column) =>
    items.filter((item) => sort.valueOf(item) !== undefined).length >= items.length * ENOUGH_VALUES
  const candidates = [
    ...axes.map((axis) => axisKey(axis)),
    ...OVERVIEW_CANDIDATE_TYPES.flatMap((type) =>
      sorts.filter((sort) => sort.field?.type === type).map((sort) => sort.key)
    )
  ]
  return (
    candidates
      .map((key) => sorts.find((sort) => sort.key === key)!)
      .find((sort) => sort && hasEnough(sort)) ?? rank
  )
}

export const tiersOf = (items: ListedItem[], axis: Axis) => {
  const order = rankedFirst(axis)
  return axis.divisions.map((division) => ({
    division,
    items: items.filter((item) => item.scores[axis.key] === division.key).toSorted(order)
  }))
}

export const orderIn = (
  items: ListedItem[],
  view: View,
  setup: { tiers: Axis[]; facets: Facet[]; searched: PublicField[]; sorts: Column[] }
) => {
  const filtered = filterItems(items, view, setup.facets, setup.searched)
  const axis = setup.tiers.find((a) => a.key === view.axis) ?? setup.tiers[0]
  if (view.mode === 'tiers' && axis) return tiersOf(filtered, axis).flatMap((tier) => tier.items)
  return sortItems(filtered, view.sort, setup.sorts)
}
