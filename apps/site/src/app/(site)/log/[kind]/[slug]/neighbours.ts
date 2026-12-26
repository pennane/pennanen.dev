import { LISTED_AT_MOST } from '../../../../../lib/log/paging'
import { itemPath, type ListedItem } from '../../../../../lib/log/present'
import type { Presentation } from '../../../../../lib/log/types'
import { facetKeys, setupOf } from '../setup'
import {
  orderIn,
  parseView,
  scopeOf,
  searchFor,
  VIEW_PARAMS,
  type View,
  type ViewDefaults
} from '../view'

type Neighbour = { title: string; href: string }

export type Neighbouring = { previous?: Neighbour; next?: Neighbour }

export type Place = {
  kind: string
  slug: string
  byDefault: Neighbouring
  defaults: Pick<ViewDefaults, 'mode' | 'sort'>
}

type ReadableParams = { get: (name: string) => string | null }

const NOTHING_ASKED = new URLSearchParams()

const beside = (ordered: ListedItem[], slug: string, search: string): Neighbouring => {
  const at = ordered.findIndex((item) => item.slug === slug)
  const linkTo = (index: number) => {
    const item = at >= 0 ? ordered[index] : undefined
    return item && { title: item.title, href: itemPath(item) + search }
  }
  return { previous: linkTo(at - 1), next: linkTo(at + 1) }
}

export const placeOf = (
  presentation: Presentation,
  items: ListedItem[],
  { kind, slug }: Pick<Place, 'kind' | 'slug'>
): Place => {
  const setup = setupOf(presentation, items, kind, {})
  const { mode, sort } = setup.defaults
  const ordered = orderIn(items, parseView(NOTHING_ASKED, setup.defaults), setup)
  return { kind, slug, byDefault: beside(ordered, slug, ''), defaults: { mode, sort } }
}

const pageWith = (items: ListedItem[], slug: string) => {
  const at = items.findIndex((item) => item.slug === slug)
  const start = Math.floor(Math.max(at, 0) / LISTED_AT_MOST) * LISTED_AT_MOST
  return items.slice(start, start + LISTED_AT_MOST)
}

const itemsShownWith = (items: ListedItem[], slug: string, view: View, params: URLSearchParams) =>
  view.mode === 'list' && scopeOf(params, view.mode) === 'page' ? pageWith(items, slug) : items

export const neighboursInView = (
  presentation: Presentation,
  items: ListedItem[],
  { kind, slug, defaults: { mode, sort } }: Place,
  search: string
): Neighbouring => {
  const params = new URLSearchParams(search)
  const setup = setupOf(presentation, items, kind, {})
  const defaults = { ...setup.defaults, mode, sort }
  const view = parseView(params, defaults)
  return beside(
    orderIn(itemsShownWith(items, slug, view, params), view, setup),
    slug,
    searchFor(view, defaults)
  )
}

export const viewSearch = (presentation: Presentation, kind: string, params: ReadableParams) => {
  const asked = new URLSearchParams(
    [...VIEW_PARAMS, ...facetKeys(presentation, kind)].flatMap((key) => {
      const value = params.get(key)
      return value ? [[key, value]] : []
    })
  ).toString()
  return asked ? `?${asked}` : ''
}
