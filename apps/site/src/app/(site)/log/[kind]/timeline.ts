import type { Timeline, TimelineMonth, TimelineStanding } from '../../../../lib/log/types'

export const STEPS = ['month', 'quarter', 'year'] as const

export type Step = (typeof STEPS)[number]

export type Selection =
  | { kind: 'now' }
  | { kind: 'month'; at: string }
  | { kind: 'year'; year: string }
  | { kind: 'item'; item: string }

export type Focus = { label: string; top: TimelineStanding[] }

export type Stint = { at: string; rank: number }[]

export type Facts = {
  first: string
  last: string
  months: number
  stints: number
  best: number
  atBest: number
  peak: string
}

export const TIMELINE_PARAMS = { at: 'at', year: 'year', item: 'item', step: 'step' }

export const NOW: Selection = { kind: 'now' }

const DEFAULT_STEP: Step = 'month'

const QUARTER_ENDS = ['03', '06', '09', '12']

const YEAR_END = '12'

const monthOf = (at: string) => at.slice(5, 7)

export const yearOf = (at: string) => at.slice(0, 4)

const KEPT_BY_STEP: Record<Step, (at: string) => boolean> = {
  month: () => true,
  quarter: (at) => QUARTER_ENDS.includes(monthOf(at)),
  year: (at) => monthOf(at) === YEAR_END
}

const MONTH_NAMES = new Intl.DateTimeFormat('en', {
  month: 'long',
  year: 'numeric',
  timeZone: 'UTC'
})

export const monthName = (at: string) => MONTH_NAMES.format(new Date(`${at}-01T00:00:00Z`))

export const columnsOf = (timeline: Timeline, step: Step): TimelineMonth[] =>
  timeline.months.filter(
    (month, at) => at === timeline.months.length - 1 || KEPT_BY_STEP[step](month.at)
  )

const rankIn = (top: TimelineStanding[], item: string) =>
  top.findIndex((standing) => standing.item === item) + 1

const lastOf = (timeline: Timeline) => timeline.months.at(-1)

const nowOf = (timeline: Timeline): Focus => ({ label: 'Now', top: lastOf(timeline)?.top ?? [] })

const heardMonth = (timeline: Timeline, at: string) =>
  timeline.months.find((month) => month.at === at && month.quietness === 'heard')

export const focusOf = (timeline: Timeline, selection: Selection): Focus => {
  switch (selection.kind) {
    case 'now':
      return nowOf(timeline)
    case 'month': {
      const month = timeline.months.find((m) => m.at === selection.at)
      return month ? { label: monthName(month.at), top: month.top } : nowOf(timeline)
    }
    case 'year': {
      const year = timeline.years.find((y) => y.year === selection.year)
      return year ? { label: year.year, top: year.top } : nowOf(timeline)
    }
    case 'item': {
      const item = timeline.items[selection.item]
      const peak = item && timeline.months.find((m) => m.at === item.peak)
      return peak
        ? { label: `${monthName(peak.at)}, peak of ${item.title}`, top: peak.top }
        : nowOf(timeline)
    }
  }
}

export const stintsOf = (months: TimelineMonth[], item: string): Stint[] => {
  const stints: Stint[] = []
  let current: Stint | undefined
  for (const month of months) {
    const rank = rankIn(month.top, item)
    if (rank === 0) {
      current = undefined
      continue
    }
    if (!current) {
      current = []
      stints.push(current)
    }
    current.push({ at: month.at, rank })
  }
  return stints
}

export const factsOf = (timeline: Timeline, item: string): Facts => {
  const stints = stintsOf(timeline.months, item)
  const points = stints.flat()
  const best = Math.min(...points.map((point) => point.rank))
  return {
    first: points[0]?.at ?? '',
    last: points.at(-1)?.at ?? '',
    months: points.length,
    stints: stints.length,
    best,
    atBest: points.filter((point) => point.rank === best).length,
    peak: timeline.items[item]?.peak ?? ''
  }
}

const ranks = (timeline: Timeline, item: string) =>
  timeline.months.some((month) => rankIn(month.top, item) > 0)

const itemWithSlug = (timeline: Timeline, slug: string) =>
  Object.entries(timeline.items).find(
    ([item, entry]) => entry.slug === slug && ranks(timeline, item)
  )?.[0]

export const selectionFrom = (params: URLSearchParams, timeline: Timeline): Selection => {
  const slug = params.get(TIMELINE_PARAMS.item)
  const year = params.get(TIMELINE_PARAMS.year)
  const at = params.get(TIMELINE_PARAMS.at)
  const item = slug ? itemWithSlug(timeline, slug) : undefined
  if (item) return { kind: 'item', item }
  if (year && timeline.years.some((y) => y.year === year)) return { kind: 'year', year }
  if (at && heardMonth(timeline, at)) return { kind: 'month', at }
  return NOW
}

const isStep = (text: string | null): text is Step => STEPS.some((step) => step === text)

export const stepFrom = (params: URLSearchParams): Step => {
  const step = params.get(TIMELINE_PARAMS.step)
  return isStep(step) ? step : DEFAULT_STEP
}

const selectionParams = (selection: Selection, timeline: Timeline): Record<string, string> => {
  switch (selection.kind) {
    case 'now':
      return {}
    case 'month':
      return { [TIMELINE_PARAMS.at]: selection.at }
    case 'year':
      return { [TIMELINE_PARAMS.year]: selection.year }
    case 'item': {
      const slug = timeline.items[selection.item]?.slug
      return slug ? { [TIMELINE_PARAMS.item]: slug } : {}
    }
  }
}

export const paramsOf = (
  selection: Selection,
  step: Step,
  timeline: Timeline
): Record<string, string> => ({
  ...(step === DEFAULT_STEP ? {} : { [TIMELINE_PARAMS.step]: step }),
  ...selectionParams(selection, timeline)
})

const selectionKey = (selection: Selection) => JSON.stringify(selection)

export const toggled = (current: Selection, next: Selection) =>
  selectionKey(current) === selectionKey(next) ? NOW : next
