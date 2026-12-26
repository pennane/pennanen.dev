'use client'

import { usePathname, useSearchParams } from 'next/navigation'
import { useState } from 'react'
import { LOADED_AT_MOST, pageIn, pagesOf } from '../../../../lib/log/paging'
import type { ListedItem } from '../../../../lib/log/present'
import type { GenreTree, Timeline } from '../../../../lib/log/types'
import { useEveryItem, type EveryItem, type Scope } from './everyItem'
import { GenreBand } from './GenreBand'
import { ItemTable } from './ItemTable'
import styles from './kind.module.css'
import { pageAt, Pager, type Paging } from './Pager'
import { TierBoard } from './TierBoard'
import { StepSwitch, TimelineChart } from './TimelineChart'
import { Toolbar } from './Toolbar'
import type { Setup } from './setup'
import { useSetup } from './useSetup'
import {
  filterItems,
  listsTheSame,
  parseView,
  scopeOf,
  searchFor,
  sortItems,
  type Mode,
  type Sort,
  type View
} from './view'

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
  sort: Sort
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

const FIRST_LOADED = `the first ${LOADED_AT_MOST}`

const countWithin = (filtered: number, whole: number, shown: number) => {
  if (shown <= LOADED_AT_MOST) return countOf(filtered, whole)
  const searched = `${FIRST_LOADED} of ${shown}`
  return filtered === whole ? searched : `${filtered} of ${searched}`
}

const pagingWithin = (paging: Paging, count: number): Paging => {
  const pages = pagesOf(count)
  return { ...paging, pages, page: Math.min(paging.page, pages) }
}

const loadedItems = (every: EveryItem) => (every.state === 'loaded' ? every.items : undefined)

const wholeOf = (listing: Listing, every: EveryItem) =>
  listing.shown <= listing.items.length ? listing.items : loadedItems(every)

type Look = { state: 'done' } | { state: 'looking' } | { state: 'failed'; retry: () => void }

const lookOf = (whole: ListedItem[] | undefined, every: EveryItem): Look => {
  if (whole) return { state: 'done' }
  return every.state === 'failed' ? every : { state: 'looking' }
}

const Progress = ({ look, count, shown }: { look: Look; count: string; shown: number }) => {
  const reach = shown > LOADED_AT_MOST ? `${FIRST_LOADED} of ${shown}` : `all ${shown}`
  switch (look.state) {
    case 'looking':
      return <>{`looking through ${reach}…`}</>
    case 'failed':
      return (
        <>
          {`could not look through ${reach}. `}
          <button type="button" className={styles.retry} onClick={look.retry}>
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
  const whole = wholeOf(listing, everyItem)
  const search = searchFor(view, defaults)
  const axis = tiers.find((a) => a.key === view.axis) ?? tiers[0]
  const mode = view.mode
  const asksForWhole = mode === 'list' && scope === 'every'
  const look: Look = asksForWhole ? lookOf(whole, everyItem) : { state: 'done' }
  const listedWhole = asksForWhole ? whole : undefined
  const items = mode === 'tiers' ? listing.tiered : (listedWhole ?? listing.items)
  const offered = mode === 'list' ? (whole ?? listing.items) : listing.tiered
  const filtered = filterItems(items, view, facets, searched)
  const paging = listedWhole ? pagingWithin(listing.paging, filtered.length) : listing.paging
  const rows = listedWhole
    ? pageIn(sortItems(filtered, view.sort, sorts), paging.page)
    : listing.items
  const listCount = listedWhole
    ? countWithin(filtered.length, listedWhole.length, listing.shown)
    : `${listing.shown}`
  const count = mode === 'list' ? listCount : countOf(filtered.length, items.length)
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
            <Progress look={look} count={count} shown={listing.shown} />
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
        <div className={styles.rows} data-look={look.state} aria-busy={look.state === 'looking'}>
          <ItemTable
            items={rows}
            axes={listedAxes}
            columns={columns}
            sort={view.sort}
            search={search}
            onSort={(sort) => onChange({ ...view, sort })}
          />
        </div>
      )}
      {mode === 'list' && <Pager {...paging} search={search} />}
    </div>
  )
}

export const KindBrowser = (listing: Listing) => {
  const { kind } = listing.paging
  const params = useSearchParams()
  const pathname = usePathname()
  const askedPage = pageAt(pathname)
  const pageSetup = useSetup(withTiered(listing.items, listing.tiered), kind, listing)
  const scope: Scope =
    askedPage === listing.paging.page
      ? scopeOf(params, parseView(params, pageSetup.defaults).mode)
      : 'every'
  const [interest, setInterest] = useState<Scope>('page')
  const everyItem = useEveryItem(
    kind,
    listing.shown,
    listing.shown <= listing.items.length ? 'page' : scope === 'every' ? scope : interest
  )
  const everySetup = useSetup(
    withTiered(loadedItems(everyItem) ?? listing.items, listing.tiered),
    kind,
    listing
  )
  const setup = {
    ...everySetup,
    defaults: { ...pageSetup.defaults, sort: listing.sort, facets: everySetup.facets }
  }
  const view = parseView(params, setup.defaults)
  const change = (next: View) =>
    window.history.replaceState(
      null,
      '',
      `${listsTheSame(view, next) ? pathname : listing.paging.base}${searchFor(next, setup.defaults)}`
    )
  return (
    <Browser
      listing={{ ...listing, paging: { ...listing.paging, page: askedPage } }}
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
  const pageSetup = useSetup(
    withTiered(listing.items, listing.tiered),
    listing.paging.kind,
    listing
  )
  const setup = { ...pageSetup, defaults: { ...pageSetup.defaults, sort: listing.sort } }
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
