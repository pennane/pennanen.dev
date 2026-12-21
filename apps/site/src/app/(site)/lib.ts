export function parseDateString(date: unknown) {
  if (!date) return null
  if (typeof date === 'number') return new Date(date)
  if (typeof date !== 'string') return undefined
  const [day, month, year] = date.split('.')
  if (!year) return null
  return new Date(parseInt(year), parseInt(month) - 1, parseInt(day))
}

const threeLetterMonth = new Intl.DateTimeFormat('en-US', { month: 'short' })

const twoDigitDay = (date: Date) => String(date.getDate()).padStart(2, '0')

export function formatDate(date: string | number | Date | undefined | null) {
  const parsed = typeof date === 'string' ? parseDateString(date) : date
  if (!parsed) return ''
  const day = new Date(parsed)
  return `${twoDigitDay(day)} ${threeLetterMonth.format(day)} ${day.getFullYear()}`
}
