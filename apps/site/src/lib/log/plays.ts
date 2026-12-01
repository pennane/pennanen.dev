export type DayPlays = { day: string; plays: number }

export type DayRange = { from: string; to: string }

export const GRAINS = ['day', 'week', 'month'] as const

export type Grain = (typeof GRAINS)[number]

export type Bucket = { from: string; to: string; plays: number }

const DAY_MS = 24 * 60 * 60 * 1000
const DAYS_SHOWN_BY_DAY = 62
const DAYS_SHOWN_BY_WEEK = 731
const DAYS_IN_A_WEEK = 7
const MONDAY_OFFSET = 6
const LAST_DAYS = 30

const toTime = (day: string) => Date.parse(`${day}T00:00:00Z`)

const toDay = (time: number) => new Date(time).toISOString().slice(0, 10)

const addDays = (day: string, days: number) => toTime(day) + days * DAY_MS

const daysBetween = (range: DayRange) =>
  Math.round((toTime(range.to) - toTime(range.from)) / DAY_MS) + 1

export const todayOf = (now: Date) => toDay(now.getTime())

export const unpackDays = (packed: number[]): DayPlays[] => {
  const byDay: DayPlays[] = []
  let dayNumber = 0
  for (let i = 0; i + 1 < packed.length; i += 2) {
    dayNumber += packed[i]
    byDay.push({ day: toDay(dayNumber * DAY_MS), plays: packed[i + 1] })
  }
  return byDay
}

export const allTimeOf = (byDay: DayPlays[], lastPlayed: string): DayRange => ({
  from: byDay[0]?.day ?? lastPlayed,
  to: lastPlayed
})

export const lastDaysOf = (today: string): DayRange => ({
  from: toDay(addDays(today, 1 - LAST_DAYS)),
  to: today
})

export const lastTwelveMonthsOf = (today: string): DayRange => {
  const date = new Date(toTime(today))
  date.setUTCFullYear(date.getUTCFullYear() - 1)
  return { from: toDay(date.getTime() + DAY_MS), to: today }
}

export const sameRange = (a: DayRange, b: DayRange) => a.from === b.from && a.to === b.to

export const playsIn = (byDay: DayPlays[], range: DayRange) =>
  byDay
    .filter(({ day }) => day >= range.from && day <= range.to)
    .reduce((sum, { plays }) => sum + plays, 0)

export const grainOf = (range: DayRange): Grain => {
  const days = daysBetween(range)
  if (days <= DAYS_SHOWN_BY_DAY) return 'day'
  if (days <= DAYS_SHOWN_BY_WEEK) return 'week'
  return 'month'
}

const startOf = (day: string, grain: Grain) => {
  const date = new Date(toTime(day))
  if (grain === 'week')
    return toDay(addDays(day, -((date.getUTCDay() + MONDAY_OFFSET) % DAYS_IN_A_WEEK)))
  if (grain === 'month') return `${day.slice(0, 7)}-01`
  return day
}

const nextStart = (start: string, grain: Grain) => {
  if (grain === 'day') return toDay(addDays(start, 1))
  if (grain === 'week') return toDay(addDays(start, DAYS_IN_A_WEEK))
  const date = new Date(toTime(start))
  date.setUTCMonth(date.getUTCMonth() + 1)
  return toDay(date.getTime())
}

export const bucketsOf = (byDay: DayPlays[], range: DayRange, grain: Grain): Bucket[] => {
  const buckets: Bucket[] = []
  for (let start = startOf(range.from, grain); start <= range.to; start = nextStart(start, grain)) {
    const end = toDay(toTime(nextStart(start, grain)) - DAY_MS)
    const from = start < range.from ? range.from : start
    const to = end > range.to ? range.to : end
    buckets.push({ from, to, plays: playsIn(byDay, { from, to }) })
  }
  return buckets
}

const dayFormat = new Intl.DateTimeFormat('en-GB', {
  day: 'numeric',
  month: 'short',
  year: 'numeric',
  timeZone: 'UTC'
})

const monthFormat = new Intl.DateTimeFormat('en-GB', {
  month: 'long',
  year: 'numeric',
  timeZone: 'UTC'
})

export const dayPhrase = (day: string) => dayFormat.format(toTime(day))

export const bucketPhrase = (bucket: Bucket, grain: Grain) => {
  if (grain === 'day') return dayPhrase(bucket.from)
  if (grain === 'month') return monthFormat.format(toTime(bucket.from))
  return `week of ${dayPhrase(bucket.from)}`
}

export type Tick = { index: number; label: string }

const MOST_TICKS = 7
const DAYS_BETWEEN_DAY_TICKS = 7

const shortMonthFormat = new Intl.DateTimeFormat('en-GB', { month: 'short', timeZone: 'UTC' })

const shortDayFormat = new Intl.DateTimeFormat('en-GB', {
  day: 'numeric',
  month: 'short',
  timeZone: 'UTC'
})

const startsAMonth = (bucket: Bucket, grain: Grain) =>
  grain === 'week' ? Number(bucket.to.slice(8, 10)) <= DAYS_IN_A_WEEK : bucket.from.endsWith('-01')

const tickLabel = (bucket: Bucket, grain: Grain) => {
  if (grain === 'day') return shortDayFormat.format(toTime(bucket.from))
  const month = grain === 'week' ? bucket.to.slice(0, 7) : bucket.from.slice(0, 7)
  if (grain === 'month' || month.endsWith('-01')) return month.slice(0, 4)
  return shortMonthFormat.format(toTime(`${month}-01`))
}

const candidatesOf = (buckets: Bucket[], grain: Grain) =>
  buckets.flatMap((bucket, index) => {
    if (grain === 'day') return index % DAYS_BETWEEN_DAY_TICKS === 0 ? [index] : []
    if (grain === 'month') return bucket.from.slice(5, 7) === '01' ? [index] : []
    return startsAMonth(bucket, grain) ? [index] : []
  })

export const ticksOf = (buckets: Bucket[], grain: Grain): Tick[] => {
  const candidates = candidatesOf(buckets, grain)
  const every = Math.max(1, Math.ceil(candidates.length / MOST_TICKS))
  return candidates
    .filter((_, i) => i % every === 0)
    .map((index) => ({ index, label: tickLabel(buckets[index], grain) }))
}

export const spanOf = (buckets: Bucket[], first: number, last: number): DayRange => {
  const [from, to] = first <= last ? [first, last] : [last, first]
  return { from: buckets[from].from, to: buckets[to].to }
}
