'use client'

import { X } from 'lucide-react'
import { useMemo, useState, type PointerEvent, type ReactNode } from 'react'
import { MetaLine } from '../../../../../components/MetaLine'
import { Gap, Stack } from '../../../../../components/Stack'
import { WrapInBox } from '../../../../../components/WrapInBox'
import {
  allTimeOf,
  bucketPhrase,
  bucketsOf,
  dayPhrase,
  grainOf,
  lastDaysOf,
  lastTwelveMonthsOf,
  playsIn,
  spanOf,
  ticksOf,
  todayOf,
  unpackDays,
  type Bucket,
  type DayPlays,
  type DayRange,
  type Grain
} from '../../../../../lib/log/plays'
import type { ListedItem } from '../../../../../lib/log/present'
import type { PlayHistory, PublicItem } from '../../../../../lib/log/public-api'
import type { Presentation } from '../../../../../lib/log/types'
import { ItemList } from '../../components/ItemRow'
import { usePresentation } from '../../components/PresentationContext'
import { EditionTabs } from './EditionTabs'
import styles from './item.module.css'
import { everyPartOf, mapTracklists, withoutEmptyEditions, type Tracklists } from './tracklists'

export type ListenedPart = {
  key: string
  title: ReactNode
  facts: ReactNode
  days: number[]
  allTime: string | undefined
  heard: 'played' | 'unplayed'
}

export type ListenedWorks = {
  kind: string
  title: string
  items: {
    listed: ListedItem
    listing: PublicItem['listing']
    days: number[]
    allTimePlays: number
  }[]
}

const PRESETS = ['all-time', 'last-12-months', 'last-30-days'] as const

type Preset = (typeof PRESETS)[number]

type Choice = { kind: Preset; range: DayRange } | { kind: 'drawn'; range: DayRange; back: Choice }

type Drawing = { first: number; last: number }

const PRESET_LABELS: Record<Preset, string> = {
  'all-time': 'all time',
  'last-12-months': '12 months',
  'last-30-days': '30 days'
}

const PLAYS_FACT = 'plays'
const MOST_PLAYED_SHOWN = 10

type WorksShown = 'every' | 'most-played'

const WORKS_SHOWN_BY_KIND: Record<string, WorksShown> = { album: 'every' }

const shownCountOf = (kind: string, count: number) =>
  (WORKS_SHOWN_BY_KIND[kind] ?? 'most-played') === 'every'
    ? count
    : Math.min(count, MOST_PLAYED_SHOWN)
const CHART_HEIGHT = 100
const BAR_WIDTH = 0.7
const BAR_INSET = (1 - BAR_WIDTH) / 2
const SHORTEST_BAR = 2

const playsLabel = (plays: number) => `${plays} ${plays === 1 ? 'play' : 'plays'}`

const presetRange = (preset: Preset, allTime: DayRange) => {
  if (preset === 'all-time') return allTime
  const today = todayOf(new Date())
  return preset === 'last-12-months' ? lastTwelveMonthsOf(today) : lastDaysOf(today)
}

const rangePhrase = (range: DayRange) => `from ${dayPhrase(range.from)} to ${dayPhrase(range.to)}`

const choicePhrase = (choice: Choice) => {
  if (choice.kind === 'last-12-months') return 'in the last 12 months'
  if (choice.kind === 'last-30-days') return 'in the last 30 days'
  return rangePhrase(choice.range)
}

const backOf = (choice: Choice) => (choice.kind === 'drawn' ? choice.back : choice)

const indexAt = (event: PointerEvent<HTMLDivElement>, count: number) => {
  const box = event.currentTarget.getBoundingClientRect()
  const index = Math.floor(((event.clientX - box.left) / box.width) * count)
  return Math.min(count - 1, Math.max(0, index))
}

const playsBetween = (buckets: Bucket[], drawing: Drawing) =>
  buckets
    .slice(Math.min(drawing.first, drawing.last), Math.max(drawing.first, drawing.last) + 1)
    .reduce((sum, bucket) => sum + bucket.plays, 0)

const Bars = ({ buckets, lit }: { buckets: Bucket[]; lit: (index: number) => boolean }) => {
  const busiest = Math.max(1, ...buckets.map((bucket) => bucket.plays))
  return (
    <svg
      className={styles.bars}
      viewBox={`0 0 ${buckets.length} ${CHART_HEIGHT}`}
      preserveAspectRatio="none"
      aria-hidden
    >
      {buckets.map((bucket, i) => {
        const height =
          bucket.plays === 0 ? 0 : Math.max(SHORTEST_BAR, (bucket.plays / busiest) * CHART_HEIGHT)
        return (
          <rect
            key={bucket.from}
            className={lit(i) ? styles.litBar : styles.bar}
            x={i + BAR_INSET}
            y={CHART_HEIGHT - height}
            width={BAR_WIDTH}
            height={height}
          />
        )
      })}
    </svg>
  )
}

const Chart = ({
  buckets,
  grain,
  onHover,
  onDraw
}: {
  buckets: Bucket[]
  grain: Grain
  onHover: (line: string | undefined) => void
  onDraw: (range: DayRange) => void
}) => {
  const [drawing, setDrawing] = useState<Drawing>()
  const [hovered, setHovered] = useState<number>()
  const count = buckets.length
  const busiest = Math.max(0, ...buckets.map((bucket) => bucket.plays))
  const low = drawing && Math.min(drawing.first, drawing.last)
  const high = drawing && Math.max(drawing.first, drawing.last)

  const show = (index: number, now: Drawing | undefined) =>
    onHover(
      now
        ? `${playsLabel(playsBetween(buckets, now))} ${rangePhrase(spanOf(buckets, now.first, now.last))}`
        : `${bucketPhrase(buckets[index], grain)}: ${playsLabel(buckets[index].plays)}`
    )

  const start = (event: PointerEvent<HTMLDivElement>) => {
    event.currentTarget.setPointerCapture(event.pointerId)
    const index = indexAt(event, count)
    const now = { first: index, last: index }
    setDrawing(now)
    show(index, now)
  }

  const move = (event: PointerEvent<HTMLDivElement>) => {
    const index = indexAt(event, count)
    const now = drawing && { ...drawing, last: index }
    setHovered(index)
    setDrawing(now)
    show(index, now)
  }

  const finish = () => {
    setDrawing(undefined)
    onHover(undefined)
    if (drawing && drawing.first !== drawing.last)
      onDraw(spanOf(buckets, drawing.first, drawing.last))
  }

  const leave = () => {
    setHovered(undefined)
    if (!drawing) onHover(undefined)
  }

  return (
    <div className={styles.chart}>
      <div className={styles.scale} aria-hidden>
        <span>{busiest}</span>
        <span>0</span>
      </div>
      <div className={styles.plot}>
        <Bars
          buckets={buckets}
          lit={(i) =>
            low !== undefined && high !== undefined ? i >= low && i <= high : i === hovered
          }
        />
        {low !== undefined && high !== undefined && (
          <div
            className={styles.drawn}
            style={{
              left: `${(low / count) * 100}%`,
              width: `${((high - low + 1) / count) * 100}%`
            }}
          />
        )}
        <div
          className={styles.canvas}
          role="img"
          aria-label={`plays per ${grain}; drag across to pick a stretch of time`}
          onPointerDown={start}
          onPointerMove={move}
          onPointerUp={finish}
          onPointerCancel={() => setDrawing(undefined)}
          onPointerLeave={leave}
        />
      </div>
      <div className={styles.ticks} aria-hidden>
        {ticksOf(buckets, grain).map((tick) => (
          <span key={tick.index} style={{ left: `${(tick.index / count) * 100}%` }}>
            {tick.label}
          </span>
        ))}
      </div>
    </div>
  )
}

const RangePicker = ({
  allTime,
  choice,
  onChoose
}: {
  allTime: DayRange
  choice: Choice
  onChoose: (choice: Choice) => void
}) => {
  const pickDay = (edge: keyof DayRange) => (day: string) => {
    const range = { ...choice.range, [edge]: day }
    if (day && range.from <= range.to) onChoose({ kind: 'drawn', range, back: backOf(choice) })
  }
  return (
    <div className={styles.ranges}>
      <div className={styles.segments}>
        {PRESETS.map((preset) => (
          <button
            key={preset}
            type="button"
            aria-pressed={choice.kind === preset}
            onClick={() => onChoose({ kind: preset, range: presetRange(preset, allTime) })}
          >
            {PRESET_LABELS[preset]}
          </button>
        ))}
      </div>
      <span className={styles.dates} data-drawn={choice.kind === 'drawn'}>
        <input
          type="date"
          aria-label="from"
          value={choice.range.from}
          onChange={(event) => pickDay('from')(event.target.value)}
        />
        –
        <input
          type="date"
          aria-label="to"
          value={choice.range.to}
          onChange={(event) => pickDay('to')(event.target.value)}
        />
        <button
          type="button"
          className={styles.undraw}
          aria-label="back to the range before"
          title="back"
          disabled={choice.kind !== 'drawn'}
          onClick={() => choice.kind === 'drawn' && onChoose(choice.back)}
        >
          <X size={14} />
        </button>
      </span>
    </div>
  )
}

const playsNameOf = (presentation: Presentation, kind: string) =>
  presentation.kinds[kind]?.fieldNames[PLAYS_FACT] ?? PLAYS_FACT

const withPlays = (listed: ListedItem, plays: number, name: string): ListedItem => ({
  ...listed,
  rowFacts: [
    ...listed.rowFacts.filter((fact) => fact.key !== PLAYS_FACT),
    { key: PLAYS_FACT, name, value: String(plays) }
  ]
})

type ShownPart = { part: ListenedPart; listened: string | undefined }

const Tracklist = ({ items }: { items: ShownPart[] }) => (
  <ol className={styles.parts}>
    {items.map(({ part, listened }) => (
      <li key={part.key} className={part.heard === 'unplayed' ? styles.unplayed : undefined}>
        {part.title}
        <MetaLine>
          {part.facts}
          {listened && <span>{listened}</span>}
        </MetaLine>
      </li>
    ))}
  </ol>
)

const Parts = ({ tracklists }: { tracklists: Tracklists<ShownPart> }) => (
  <section>
    <Stack gap={Gap.large} alignItems="stretch">
      <header>
        <WrapInBox>
          <h3>{tracklists.title}</h3>
        </WrapInBox>
      </header>
      {tracklists.shape === 'one' ? (
        <Tracklist items={tracklists.parts} />
      ) : (
        <EditionTabs editions={tracklists.editions.map(({ label }) => label)}>
          {tracklists.editions.map(({ label, parts }) => (
            <Tracklist key={label.position} items={parts} />
          ))}
        </EditionTabs>
      )}
    </Stack>
  </section>
)

const offTheListPhrase = (count: number) => `${count} off the list`

const Works = ({
  works,
  listed,
  more,
  unlisted
}: {
  works: ListenedWorks
  listed: ListedItem[]
  more: number
  unlisted: ListedItem[]
}) => {
  const [offTheList, setOffTheList] = useState<'hidden' | 'shown'>('hidden')
  return (
    <section>
      <Stack gap={Gap.large} alignItems="stretch">
        <header className={styles.worksHeading}>
          <WrapInBox>
            <h3>{works.title}</h3>
          </WrapInBox>
          {unlisted.length > 0 && (
            <button
              type="button"
              className={styles.reveal}
              aria-expanded={offTheList === 'shown'}
              onClick={() => setOffTheList(offTheList === 'shown' ? 'hidden' : 'shown')}
            >
              {offTheList === 'shown' ? '−' : '+'}
              {offTheListPhrase(unlisted.length)}
            </button>
          )}
        </header>
        <ItemList items={listed} />
        {more > 0 && (
          <MetaLine>
            <span>
              and {more} more {works.title}
            </span>
          </MetaLine>
        )}
        {offTheList === 'shown' && (
          <div className={styles.offTheList}>
            <ItemList items={unlisted} />
          </div>
        )}
      </Stack>
    </section>
  )
}

export const Listening = ({
  history,
  allTime,
  parts,
  works
}: {
  history: PlayHistory
  allTime: string
  parts?: Tracklists<ListenedPart>
  works: ListenedWorks[]
}) => {
  const presentation = usePresentation()
  const byDay = useMemo(() => unpackDays(history.days), [history.days])
  const unpackedParts = useMemo(
    () =>
      parts &&
      mapTracklists(parts, (items) =>
        items.map((part) => ({ part, byDay: unpackDays(part.days) }))
      ),
    [parts]
  )
  const unpackedWorks = useMemo(
    () =>
      works.map((each) => ({
        works: each,
        items: each.items.map((item) => ({ ...item, byDay: unpackDays(item.days) }))
      })),
    [works]
  )
  const wholeSpan = allTimeOf(byDay, history.lastPlayed)
  const [choice, setChoice] = useState<Choice>({ kind: 'all-time', range: wholeSpan })
  const [hoverLine, setHoverLine] = useState<string>()
  const grain = grainOf(choice.range)
  const buckets = bucketsOf(byDay, choice.range, grain)
  const isAllTime = choice.kind === 'all-time'
  const line = isAllTime
    ? allTime
    : `${playsLabel(playsIn(byDay, choice.range))} ${choicePhrase(choice)}`
  const playedIn = (days: DayPlays[]) => playsIn(days, choice.range)
  const partsShown =
    unpackedParts &&
    withoutEmptyEditions(
      mapTracklists(unpackedParts, (items) =>
        items.flatMap(({ part, byDay: partDays }): ShownPart[] => {
          if (isAllTime) return [{ part, listened: part.allTime }]
          const plays = playedIn(partDays)
          return plays > 0 ? [{ part, listened: playsLabel(plays) }] : []
        })
      )
    )
  const worksShown = unpackedWorks
    .map(({ works: each, items }) => {
      const played = items
        .map(({ listed, listing, byDay: workDays, allTimePlays }) => ({
          listed,
          listing,
          plays: isAllTime ? allTimePlays : playedIn(workDays)
        }))
        .filter(({ plays }) => plays > 0)
        .sort((a, b) => b.plays - a.plays)
      const onTheList = played.filter(({ listing }) => listing === 'listed')
      return {
        works: each,
        listed: onTheList
          .slice(0, shownCountOf(each.kind, onTheList.length))
          .map(({ listed, plays }) =>
            withPlays(listed, plays, playsNameOf(presentation, each.kind))
          ),
        more: onTheList.length - shownCountOf(each.kind, onTheList.length),
        unlisted: played
          .filter(({ listing }) => listing === 'unlisted')
          .map(({ listed, plays }) =>
            withPlays(listed, plays, playsNameOf(presentation, each.kind))
          )
      }
    })
    .filter(({ listed, unlisted }) => listed.length + unlisted.length > 0)
  return (
    <>
      <section>
        <Stack gap={Gap.medium} alignItems="stretch">
          <RangePicker allTime={wholeSpan} choice={choice} onChoose={setChoice} />
          <MetaLine>
            <span>{hoverLine ?? line}</span>
          </MetaLine>
          <Chart
            buckets={buckets}
            grain={grain}
            onHover={setHoverLine}
            onDraw={(range) => setChoice({ kind: 'drawn', range, back: backOf(choice) })}
          />
        </Stack>
      </section>
      {partsShown && everyPartOf(partsShown).length > 0 && <Parts tracklists={partsShown} />}
      {worksShown.map(({ works: each, listed, more, unlisted }) => (
        <Works key={each.kind} works={each} listed={listed} more={more} unlisted={unlisted} />
      ))}
    </>
  )
}
