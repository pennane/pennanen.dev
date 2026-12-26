import { ITEMS_PER_CHUNK, pageIn } from '../../../../lib/log/paging'
import { toListed, type ListedItem } from '../../../../lib/log/present'
import { logPublic } from '../../../../lib/log/public-api'
import type { Presentation } from '../../../../lib/log/types'
import { kindAxes } from './setup'
import { AUTO_SORT, overviewSort, RANK_SORT, sortItems, sortsFor, type Sort } from './view'

export type Listing = { items: ListedItem[]; sort: Sort }

const forward = (by: string): Sort => ({ by, direction: 'forward' })

const LOG_ORDERS = [AUTO_SORT, RANK_SORT]

const sortsOf = (presentation: Presentation, kind: string) =>
  sortsFor(kindAxes(presentation, kind), presentation.fields[kind] ?? [], presentation.kinds[kind])

const inLogOrder = async (
  presentation: Presentation,
  kind: string,
  page: number
): Promise<Listing> => {
  const items = (await logPublic.items(kind, page)).map((item) => toListed(item, presentation))
  return { items, sort: forward(RANK_SORT) }
}

const wholeInItsSort = async (
  presentation: Presentation,
  kind: string
): Promise<Listing | undefined> => {
  const settings = presentation.kinds[kind]
  if (!settings || LOG_ORDERS.includes(settings.overview.sort)) return undefined
  const { shown } = await logPublic.kind(kind)
  if (shown > ITEMS_PER_CHUNK) return undefined
  const items = (await logPublic.chunk(kind, 0)).map((item) => toListed(item, presentation))
  const sorts = sortsOf(presentation, kind)
  const sort = forward(overviewSort(items, kindAxes(presentation, kind), sorts, settings).key)
  return { items: sortItems(items, sort, sorts), sort }
}

export const listingPage = async (
  presentation: Presentation,
  kind: string,
  page: number
): Promise<Listing> => {
  const whole = await wholeInItsSort(presentation, kind)
  return whole
    ? { ...whole, items: pageIn(whole.items, page) }
    : inLogOrder(presentation, kind, page)
}

export const listingStart = async (presentation: Presentation, kind: string): Promise<Listing> =>
  (await wholeInItsSort(presentation, kind)) ?? inLogOrder(presentation, kind, 1)
