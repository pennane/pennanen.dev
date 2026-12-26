import { fieldsUsedAs, statusUsedAs, type ListedItem } from '../../../../lib/log/present'
import type { Axis, KindSettings, Presentation, PublicField } from '../../../../lib/log/types'
import {
  axisKey,
  columnAxes,
  defaultModeFor,
  facetsFor,
  modesOffered,
  overviewSort,
  searchedFields,
  sortsFor,
  splitsItems,
  tierAxes,
  type Column,
  type Facet,
  type Listened,
  type ViewDefaults
} from './view'

const STATUS = 'status'

export type Setup = {
  axes: Axis[]
  tiers: Axis[]
  listedAxes: Axis[]
  facets: Facet[]
  searched: PublicField[]
  sorts: Column[]
  columns: Column[]
  defaults: ViewDefaults
}

export const kindAxes = ({ axes, kinds }: Presentation, kind: string): Axis[] =>
  (kinds[kind]?.axes ?? []).flatMap((key) => axes.filter((axis) => axis.key === key))

const facetsAmong = (items: ListedItem[], kind: string, presentation: Presentation) => {
  const settings: KindSettings | undefined = presentation.kinds[kind]
  return facetsFor({
    axes: kindAxes(presentation, kind),
    statuses: settings?.statusesShown ?? [],
    tagTitle: (tag) => presentation.tagTitles[tag],
    fields: fieldsUsedAs(presentation, kind, 'filter'),
    settings,
    items
  })
}

export const facetKeys = (presentation: Presentation, kind: string) =>
  facetsAmong([], kind, presentation).map((facet) => facet.key)

export const setupOf = (
  presentation: Presentation,
  items: ListedItem[],
  kind: string,
  listened: Listened
): Setup => {
  const settings: KindSettings | undefined = presentation.kinds[kind]
  const axes = kindAxes(presentation, kind)
  const tiers = tierAxes(axes, settings)
  const listedAxes = columnAxes(axes, settings)
  const modes = modesOffered(tiers, listened)
  const unlistedAxisKeys = new Set(axes.filter((axis) => !listedAxes.includes(axis)).map(axisKey))
  const fields = presentation.fields[kind] ?? []
  const facets = facetsAmong(items, kind, presentation).filter(
    (facet) =>
      splitsItems(facet, items) && (facet.key !== STATUS || statusUsedAs(settings, 'filter'))
  )
  const sorts = sortsFor(axes, fields, settings)
  const columnKeys = new Set(fieldsUsedAs(presentation, kind, 'column').map((field) => field.key))
  const columns = sorts.filter(
    (sort) =>
      !unlistedAxisKeys.has(sort.key) &&
      (!sort.field || columnKeys.has(sort.key)) &&
      (sort.key !== STATUS || statusUsedAs(settings, 'column'))
  )
  return {
    axes,
    tiers,
    listedAxes,
    facets,
    searched: searchedFields(fields),
    sorts,
    columns,
    defaults: {
      tiers,
      facets,
      modes,
      mode: defaultModeFor(items, tiers, settings?.defaultView, modes),
      sort: { by: overviewSort(items, axes, sorts, settings).key, direction: 'forward' }
    }
  }
}
