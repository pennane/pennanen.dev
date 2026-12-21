import type { SyncReport } from './types'

export const STEAM_SYNC = 'steam'
export const IGDB_MATCH = 'igdb-match'
export const LETTERBOXD_EXPORT_FIELD = 'export'
export const SPOTIFY_HISTORY_SYNC = 'spotify-history'
export const BOOK_FACTS_SYNC = 'book-facts'
export const BOOK_EXPORT_FIELD = 'export'
export const STORYGRAPH = 'storygraph'

const DAY_MS = 24 * 60 * 60 * 1000
const OVERDUE_AFTER_MS = 2 * DAY_MS
const RUN_ONLY_ON_DEMAND = new Set([SPOTIFY_HISTORY_SYNC])

export type SyncTrouble = 'failed' | 'overdue'

export const troubleOf = (report: SyncReport, now: number): SyncTrouble | undefined => {
  if (report.state === 'failed') return 'failed'
  if (RUN_ONLY_ON_DEMAND.has(report.name)) return undefined
  if (report.lastSucceededAt && now - Date.parse(report.lastSucceededAt) > OVERDUE_AFTER_MS)
    return 'overdue'
  return undefined
}
