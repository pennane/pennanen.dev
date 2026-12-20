const splitDate = (s: string) => {
  if (s.includes('.')) {
    const [day, month, year] = s.split('.')
    if (!year) return null
    return [day, month, year]
  }
  if (s.includes('-')) {
    const [year, month, day] = s.split('-')
    if (!day) return null
    return [year, month, day]
  }

  return null
}

export function parseDateString(date: unknown) {
  if (!date) return null
  if (typeof date === 'number') return new Date(date)
  if (typeof date !== 'string') return undefined

  const parts = splitDate(date)
  if (!parts) return null

  const [year, month, day] = parts

  return new Date(Number(year), Number(month) - 1, Number(day))
}
const formatter = new Intl.DateTimeFormat('en-GB', {
  year: 'numeric',
  month: 'short',
  day: 'numeric'
})

export function formatDate(date: string | number | Date | undefined | null) {
  const parsed = typeof date === 'string' ? parseDateString(date) : date
  if (!parsed) return ''
  return formatter.format(parsed)
}
