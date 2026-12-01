'use client'

import { useState, type ReactNode } from 'react'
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
  todayOf,
  yearOf,
  yearsOf,
  type Bucket,
  type DayPlays,
  type DayRange,
  type Grain
} from '../../../../../lib/log/plays'
import type { PlayHistory } from '../../../../../lib/log/public-api'
import styles from './item.module.css'

export type ListenedPart = {
  key: string
  title: ReactNode
  facts: ReactNode
  byDay: DayPlays[]
  allTime: string | undefined
}

type Choice = { key: string; range: DayRange }

const ALL_TIME = 'all-time'
const PICKED = 'picked'
const CHART_HEIGHT = 100
const BAR_WIDTH = 0.8
const BAR_INSET = (1 - BAR_WIDTH) / 2

const playsLabel = (plays: number) => `${plays} ${plays === 1 ? 'play' : 'plays'}`

const presetsOf = (history: PlayHistory) => [
  { key: ALL_TIME, label: 'all time', rangeOf: () => allTimeOf(history) },
  {
    key: 'last-12-months',
    label: 'last 12 months',
    rangeOf: () => lastTwelveMonthsOf(todayOf(new Date()))
  },
  { key: 'last-30-days', label: 'last 30 days', rangeOf: () => lastDaysOf(todayOf(new Date())) },
  ...yearsOf(history).map((year) => ({
    key: String(year),
    label: String(year),
    rangeOf: () => yearOf(year)
  }))
]

const busiestOf = (buckets: Bucket[]) =>
  buckets.reduce<Bucket | undefined>(
    (busiest, bucket) => (bucket.plays > (busiest?.plays ?? 0) ? bucket : busiest),
    undefined
  )

const summaryOf = (byDay: DayPlays[], range: DayRange, buckets: Bucket[], grain: Grain) => {
  const busiest = busiestOf(buckets)
  return [
    playsLabel(playsIn(byDay, range)),
    `${dayPhrase(range.from)} – ${dayPhrase(range.to)}`,
    ...(busiest && grain !== 'day'
      ? [`busiest ${grain}: ${bucketPhrase(busiest, grain)}, ${playsLabel(busiest.plays)}`]
      : [])
  ].join(' · ')
}

const Chart = ({
  buckets,
  grain,
  onPick
}: {
  buckets: Bucket[]
  grain: Grain
  onPick: (range: DayRange) => void
}) => {
  const busiest = Math.max(1, ...buckets.map((bucket) => bucket.plays))
  const zoomable = grain !== 'day'
  return (
    <svg
      className={styles.chart}
      viewBox={`0 0 ${buckets.length} ${CHART_HEIGHT}`}
      preserveAspectRatio="none"
      role="img"
      aria-label={`plays per ${grain}`}
    >
      {buckets.map((bucket, i) => {
        const height = (bucket.plays / busiest) * CHART_HEIGHT
        return (
          <g
            key={bucket.from}
            className={zoomable ? styles.zoomable : undefined}
            onClick={zoomable ? () => onPick(bucket) : undefined}
          >
            <title>{`${bucketPhrase(bucket, grain)}: ${playsLabel(bucket.plays)}`}</title>
            <rect className={styles.slot} x={i} y={0} width={1} height={CHART_HEIGHT} />
            <rect
              className={styles.bar}
              x={i + BAR_INSET}
              y={CHART_HEIGHT - height}
              width={BAR_WIDTH}
              height={height}
            />
          </g>
        )
      })}
    </svg>
  )
}

const RangePicker = ({
  presets,
  choice,
  onChoose
}: {
  presets: ReturnType<typeof presetsOf>
  choice: Choice
  onChoose: (choice: Choice) => void
}) => {
  const pickDay = (edge: keyof DayRange) => (day: string) => {
    const range = { ...choice.range, [edge]: day }
    if (day && range.from <= range.to) onChoose({ key: PICKED, range })
  }
  return (
    <div className={styles.ranges}>
      {presets.map((preset) => (
        <button
          key={preset.key}
          type="button"
          className={styles.range}
          aria-pressed={choice.key === preset.key}
          onClick={() => onChoose({ key: preset.key, range: preset.rangeOf() })}
        >
          {preset.label}
        </button>
      ))}
      <span className={styles.dates}>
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
      </span>
    </div>
  )
}

export const Listening = ({
  history,
  allTime,
  parts
}: {
  history: PlayHistory
  allTime: string
  parts?: { title: string; items: ListenedPart[] }
}) => {
  const presets = presetsOf(history)
  const [choice, setChoice] = useState<Choice>({ key: ALL_TIME, range: allTimeOf(history) })
  const grain = grainOf(choice.range)
  const buckets = bucketsOf(history.byDay, choice.range, grain)
  const isAllTime = choice.key === ALL_TIME
  return (
    <>
      <section>
        <Stack gap={Gap.medium} alignItems="stretch">
          <RangePicker presets={presets} choice={choice} onChoose={setChoice} />
          <MetaLine>
            <span>
              {isAllTime ? allTime : summaryOf(history.byDay, choice.range, buckets, grain)}
            </span>
          </MetaLine>
          <div>
            <Chart
              buckets={buckets}
              grain={grain}
              onPick={(range) => setChoice({ key: PICKED, range })}
            />
            <div className={styles.chartEdges}>
              <span>{dayPhrase(choice.range.from)}</span>
              <span>by {grain}</span>
              <span>{dayPhrase(choice.range.to)}</span>
            </div>
          </div>
        </Stack>
      </section>
      {parts && (
        <section>
          <Stack gap={Gap.large} alignItems="stretch">
            <header>
              <WrapInBox>
                <h3>{parts.title}</h3>
              </WrapInBox>
            </header>
            <ol className={styles.parts}>
              {parts.items.map((part) => {
                const listened = isAllTime
                  ? part.allTime
                  : playsLabel(playsIn(part.byDay, choice.range))
                return (
                  <li key={part.key}>
                    {part.title}
                    <MetaLine>
                      {part.facts}
                      {listened && <span>{listened}</span>}
                    </MetaLine>
                  </li>
                )
              })}
            </ol>
          </Stack>
        </section>
      )}
    </>
  )
}
