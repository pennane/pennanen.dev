type NumberRange = { least: number; below: number }

const BETWEEN = '..'

export const rangeValue = (bounds: number[], band: number) =>
  `${bounds[band - 1] ?? ''}${BETWEEN}${bounds[band] ?? ''}`

export const parseRange = (value: string): NumberRange | undefined => {
  const [least, below, ...rest] = value.split(BETWEEN)
  if (below === undefined || rest.length > 0 || (!least && !below)) return undefined
  const range = {
    least: least ? Number(least) : Number.NEGATIVE_INFINITY,
    below: below ? Number(below) : Number.POSITIVE_INFINITY
  }
  return Number.isNaN(range.least) || Number.isNaN(range.below) ? undefined : range
}

export const holdsNumber = (value: string, n: number) => {
  const range = parseRange(value)
  return range ? n >= range.least && n < range.below : Number(value) === n
}

const startOf = (value: string) => parseRange(value)?.least ?? Number(value)

export const byRangeStart = (a: string, b: string) => startOf(a) - startOf(b) || 0

export const rangeLabel = (value: string, shown: (n: number) => string) => {
  const range = parseRange(value)
  if (!range) return shown(Number(value))
  if (range.least === Number.NEGATIVE_INFINITY) return `under ${shown(range.below)}`
  if (range.below === Number.POSITIVE_INFINITY) return `${shown(range.least)} +`
  return `${shown(range.least)}–${shown(range.below)}`
}

export const isNumberChoice = (value: string) =>
  parseRange(value) !== undefined || Number.isFinite(Number(value))
