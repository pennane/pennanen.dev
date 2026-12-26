'use client'

import { useSearchParams } from 'next/navigation'
import { useState } from 'react'
import { LISTED_AT_MOST, pagesOf } from '../../../../lib/log/paging'
import type { ListedItem } from '../../../../lib/log/present'
import type { GenreTree, Timeline } from '../../../../lib/log/types'
import { useEveryItem, type EveryItem, type Scope } from './everyItem'
import { GenreBand } from './GenreBand'
import { ItemTable } from './ItemTable'
import styles from './kind.module.css'
import { Pager, type Paging } from './Pager'
import { TierBoard } from './TierBoard'
import { StepSwitch, TimelineChart } from './TimelineChart'
import { Toolbar } from './Toolbar'
import type { Setup } from './setup'
import { useSetup } from './useSetup'
import { filterItems, parseView, scopeOf, searchFor, sortItems, type Mode, type View } from './view'

const MODE_LABELS: Record<Mode, string> = {
  tiers: 'tiers',
  list: 'list',
  timeline: 'timeline',
  genres: 'genres'
}

const Switch = <T extends string>({
  options,
  chosen,
  label,
  onChoose
}: {
  options: { value: T; label: string }[]
  chosen: T
  label: string
  onChoose: (value: T) => void
}) => (
  <div className={styles.switch} role="group" aria-label={label}>
    {options.map((option) => (
      <button
        key={option.value}
        type="button"
        aria-pressed={option.value === chosen}
        onClick={() => onChoose(option.value)}
      >
        {option.label}
      </button>
    ))}
  </div>
)

type Listing = {
  items: ListedItem[]
  tiered: ListedItem[]
  shown: number
  paging: Paging
  timeline?: Timeline
  genres?: GenreTree
}

const withTiered = (items: ListedItem[], tiered: ListedItem[]) => {
  const listed = new Set(items.map((item) => item.slug))
  return [...items, ...tiered.filter((item) => !listed.has(item.slug))]
}

const countOf = (filtered: number, of: number) =>
  filtered === of ? `${of}` : `${filtered} of ${of}`

const pageIn = (items: ListedItem[], page: number) =>
  items.slice((page - 1) * LISTED_AT_MOST, page * LISTED_AT_MOST)

const pagingWithin = (paging: Paging, count: number): Paging => {
  const pages = pagesOf(count)
  return { ...paging, pages, page: Math.min(paging.page, pages) }
}

const loadedItems = (every: EveryItem) => (every.state === 'loaded' ? every.items : undefined)

const Progress = ({ every, count, shown }: { every: EveryItem; count: string; shown: number }) => {
  switch (every.state) {
    case 'loading':
      return <>{`${count} on this page, looking through all ${shown}…`}</>
    case 'failed':
      return (
        <>
          {`${count} on this page, the rest did not load. `}
          <button type="button" className={styles.retry} onClick={every.retry}>
            try again
          </button>
        </>
      )
    default:
      return <>{count}</>
  }
}

const Browser = ({
  listing,
  everyItem,
  scope,
  setup,
  view,
  params,
  onChange,
  onInterest
}: {
  listing: Listing
  everyItem: EveryItem
  scope: Scope
  setup: Setup
  view: View
  params: URLSearchParams
  onChange: (view: View) => void
  onInterest: () => void
}) => {
  const { tiers, listedAxes, facets, searched, sorts, columns, defaults } = setup
  const every = loadedItems(everyItem)
  const search = searchFor(view, defaults)
  const axis = tiers.find((a) => a.key === view.axis) ?? tiers[0]
  const mode = view.mode
  const listedEvery = mode === 'list' && scope === 'every' ? every : undefined
  const items = mode === 'tiers' ? listing.tiered : (listedEvery ?? listing.items)
  const offered = mode === 'list' ? (every ?? listing.items) : listing.tiered
  const filtered = filterItems(items, view, facets, searched)
  const sorted = sortItems(filtered, view.sort, sorts)
  const paging = listedEvery ? pagingWithin(listing.paging, filtered.length) : listing.paging
  const rows = listedEvery ? pageIn(sorted, paging.page) : sorted
  const unfiltered = mode === 'list' && filtered.length === items.length
  const count = unfiltered
    ? `${listedEvery?.length ?? listing.shown}`
    : countOf(filtered.length, items.length)
  const progress: EveryItem =
    mode === 'list' && scope === 'every' ? everyItem : { state: 'waiting' }
  return (
    <div className={styles.browser}>
      <div className={styles.bar}>
        {defaults.modes.length > 1 && (
          <Switch
            label="view"
            options={defaults.modes.map((m) => ({ value: m, label: MODE_LABELS[m] }))}
            chosen={mode}
            onChoose={(next) => onChange({ ...view, mode: next })}
          />
        )}
        {mode === 'tiers' && tiers.length > 1 && axis && (
          <Switch
            label="axis"
            options={tiers.map((a) => ({ value: a.key, label: a.name }))}
            chosen={axis.key}
            onChoose={(key) => onChange({ ...view, axis: key })}
          />
        )}
        {mode === 'timeline' && listing.timeline && (
          <StepSwitch timeline={listing.timeline} params={params} className={styles.switch} />
        )}
      </div>
      {(mode === 'list' || mode === 'tiers') && (
        <>
          <Toolbar
            items={offered}
            facets={facets}
            searched={searched}
            view={view}
            onChange={onChange}
            onInterest={mode === 'list' ? onInterest : () => undefined}
          />
          <p className={styles.count}>
            <Progress every={progress} count={count} shown={listing.shown} />
          </p>
        </>
      )}
      {mode === 'timeline' && listing.timeline && (
        <TimelineChart kind={listing.paging.kind} timeline={listing.timeline} params={params} />
      )}
      {mode === 'genres' && listing.genres && (
        <GenreBand kind={listing.paging.kind} tree={listing.genres} />
      )}
      {mode === 'tiers' && axis && <TierBoard items={filtered} axis={axis} search={search} />}
      {mode === 'list' && <Pager {...paging} search={search} />}
      {mode === 'list' && (
        <ItemTable
          items={rows}
          axes={listedAxes}
          columns={columns}
          sort={view.sort}
          search={search}
          onSort={(sort) => onChange({ ...view, sort })}
        />
      )}
      {mode === 'list' && <Pager {...paging} search={search} />}
    </div>
  )
}

export const KindBrowser = (listing: Listing) => {
  const { kind } = listing.paging
  const params = useSearchParams()
  const pageSetup = useSetup(withTiered(listing.items, listing.tiered), kind, listing)
  const scope = scopeOf(params, parseView(params, pageSetup.defaults).mode)
  const [interest, setInterest] = useState<Scope>('page')
  const everyItem = useEveryItem(kind, listing.shown, scope === 'every' ? scope : interest)
  const everySetup = useSetup(
    withTiered(loadedItems(everyItem) ?? listing.items, listing.tiered),
    kind,
    listing
  )
  const setup = {
    ...everySetup,
    defaults: { ...pageSetup.defaults, facets: everySetup.facets }
  }
  const view = parseView(params, setup.defaults)
  const change = (next: View) =>
    window.history.replaceState(
      null,
      '',
      `${window.location.pathname}${searchFor(next, setup.defaults)}`
    )
  return (
    <Browser
      listing={listing}
      everyItem={everyItem}
      scope={scope}
      setup={setup}
      view={view}
      params={params}
      onChange={change}
      onInterest={() => setInterest('every')}
    />
  )
}

const NO_PARAMS = new URLSearchParams()

export const DefaultBoard = (listing: Listing) => {
  const setup = useSetup(withTiered(listing.items, listing.tiered), listing.paging.kind, listing)
  return (
    <Browser
      listing={listing}
      everyItem={{ state: 'waiting' }}
      scope="page"
      setup={setup}
      view={parseView(NO_PARAMS, setup.defaults)}
      params={NO_PARAMS}
      onChange={() => undefined}
      onInterest={() => undefined}
    />
  )
}
