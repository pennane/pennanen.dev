import { logPublic } from '../../../../lib/log/public-api'
import { kindTitle, publicKinds, type ListedItem } from '../../../../lib/log/present'
import type { Presentation } from '../../../../lib/log/types'
import { listingStart } from '../[kind]/listing'

export type KindOverview = {
  kind: string
  title: string
  items: ListedItem[]
  count: number
  shown: number
}

export const kindOverview = async (
  presentation: Presentation,
  kind: string
): Promise<KindOverview> => {
  const settings = presentation.kinds[kind]
  const [{ items }, { shown: count }] = await Promise.all([
    listingStart(presentation, kind),
    logPublic.kind(kind)
  ])
  return {
    kind,
    title: kindTitle(presentation, kind),
    items,
    count,
    shown: settings.overview.count
  }
}

export const logOverview = async (presentation: Presentation) =>
  (
    await Promise.all(
      publicKinds(presentation)
        .filter((kind) => presentation.kinds[kind].overview.place === 'log-page')
        .map((kind) => kindOverview(presentation, kind))
    )
  ).filter((overview) => overview.items.length > 0)

export const listed = (words: string[]) =>
  words.length < 2 ? words.join('') : `${words.slice(0, -1).join(', ')} and ${words.at(-1)}`

export const countsOf = (overviews: KindOverview[]) =>
  overviews.map(({ count, title }) => `${count} ${title}`)

export const postersOf = (items: ListedItem[]) => items.flatMap((item) => item.tile?.url ?? [])

export const roundRobin = <T>(lists: T[][]): T[] =>
  Array.from({ length: Math.max(0, ...lists.map((list) => list.length)) }).flatMap((_, i) =>
    lists.flatMap((list) => (i < list.length ? [list[i]] : []))
  )
