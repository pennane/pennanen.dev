import { itemPath, type ListedItem } from '../../../../../lib/log/present'
import type { Presentation } from '../../../../../lib/log/types'
import type { Listing } from '../listing'
import { facetKeys, setupOf } from '../setup'
import { orderIn, parseView, searchFor, VIEW_PARAMS, type ViewDefaults } from '../view'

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
  { items, sort }: Listing,
  { kind, slug }: Pick<Place, 'kind' | 'slug'>
): Place => {
  const setup = setupOf(presentation, items, kind, {})
  const { mode } = setup.defaults
  const ordered = orderIn(items, parseView(NOTHING_ASKED, { ...setup.defaults, sort }), setup)
  return { kind, slug, byDefault: beside(ordered, slug, ''), defaults: { mode, sort } }
}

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
  return beside(orderIn(items, view, setup), slug, searchFor(view, defaults))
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
