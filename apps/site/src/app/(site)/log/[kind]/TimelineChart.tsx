'use client'

import { useEffect, useLayoutEffect, useRef, type CSSProperties, type MouseEvent } from 'react'
import type { Timeline, TimelineMonth } from '../../../../lib/log/types'
import styles from './timeline.module.css'
import {
  columnsOf,
  factsOf,
  focusOf,
  monthName,
  NOW,
  paramsOf,
  selectionFrom,
  stepFrom,
  STEPS,
  stintsOf,
  TIMELINE_PARAMS,
  toggled,
  yearOf,
  type Facts,
  type Selection,
  type Step,
  type Stint
} from './timeline'
import { ItemLink } from '../components/ItemLink'

const TOP = 10
const ROW = 26
const PAD_TOP = 24
const PAD_BOTTOM = 28
const PAD_RIGHT = 128
const PAD_LEFT = 10
const COLUMN_OVERHANG = 6
const QUIET_SHARE = 0.3
const LEAST_QUIET_WIDTH = 3
const LABEL_SPACING = 34
const NAME_LIFT = 8
const NAME_GAP = 8
const EDGE_NAME_LENGTH = 16
const RANK_INSET = 4
const YEAR_INSET = 3
const YEAR_BASELINE = 10
const LIT_DOT = 3.5
const GRAY_DOT = 2

const PALETTE = [
  '#e6194b',
  '#3cb44b',
  'light-dark(#b07a00, #ffb000)',
  '#4363d8',
  '#f58231',
  '#911eb4',
  'light-dark(#13808b, #2bb3c0)',
  '#d63fa0',
  'light-dark(#6f7100, #9a9d00)',
  '#8b5a2b'
]

const STEP_WIDTHS: Record<Step, number> = { month: 10, quarter: 30, year: 70 }

const NAMED_STINT_LENGTHS: Record<Step, number> = { month: 6, quarter: 2, year: 1 }

const STEP_LABELS: Record<Step, string> = { month: 'monthly', quarter: 'quarterly', year: 'yearly' }

type Counting = { digits: number; unit: string }

const PLAYS: Counting = { digits: 0, unit: 'plays' }

const COUNTING_BY_KIND: Record<string, Counting> = { album: { digits: 1, unit: 'full listens' } }

type Column = { month: TimelineMonth; x: number; width: number }

const layOut = (months: TimelineMonth[], step: Step) => {
  const columns: Column[] = []
  let left = PAD_LEFT
  for (const month of months) {
    const width =
      month.quietness === 'quiet'
        ? Math.max(LEAST_QUIET_WIDTH, STEP_WIDTHS[step] * QUIET_SHARE)
        : STEP_WIDTHS[step]
    columns.push({ month, x: left + width / 2, width })
    left += width
  }
  return { columns, width: left + PAD_RIGHT }
}

const yOf = (rank: number) => PAD_TOP + (rank - 1) * ROW + ROW / 2

const CHART_HEIGHT = PAD_TOP + TOP * ROW + PAD_BOTTOM

const curve = (points: { x: number; y: number }[]) =>
  points
    .map((point, at) => {
      if (at === 0) return `M${point.x} ${point.y}`
      const before = points[at - 1]
      const middle = (before.x + point.x) / 2
      return `C${middle} ${before.y} ${middle} ${point.y} ${point.x} ${point.y}`
    })
    .join(' ')

type YearMark = { year: string; x: number; labelled: 'labelled' | 'unlabelled' }

const yearMarksOf = (columns: Column[]) => {
  const marks: YearMark[] = []
  let lastLabelX = Number.NEGATIVE_INFINITY
  for (const column of columns) {
    if (column.month.quietness === 'quiet') continue
    const year = yearOf(column.month.at)
    if (marks.at(-1)?.year === year) continue
    const fits = column.x - lastLabelX >= LABEL_SPACING
    if (fits) lastLabelX = column.x
    marks.push({ year, x: column.x - column.width / 2, labelled: fits ? 'labelled' : 'unlabelled' })
  }
  return marks
}

const columnChosen = (selection: Selection, at: string) =>
  (selection.kind === 'month' && selection.at === at) ||
  (selection.kind === 'year' && yearOf(at) === selection.year)

const itemsIn = (columns: Column[]) => [
  ...new Set(columns.flatMap((column) => column.month.top.map((standing) => standing.item)))
]

type Drawn = { item: string; color: string | undefined; chosen: 'chosen' | 'other' }

const drawOrder = (a: Drawn, b: Drawn) =>
  Number(a.chosen === 'chosen') - Number(b.chosen === 'chosen') ||
  Number(a.color !== undefined) - Number(b.color !== undefined)

const inked = (color: string | undefined) =>
  color ? ({ '--ink': color } as CSSProperties) : undefined

const shortened = (title: string, length: number) =>
  title.length > length ? `${title.slice(0, length - 1).trimEnd()}…` : title

const classes = (...names: (string | false | undefined)[]) => names.filter(Boolean).join(' ')

const stopped = (act: () => void) => (event: MouseEvent) => {
  event.stopPropagation()
  act()
}

const Chart = ({
  timeline,
  selection,
  step,
  colorOf,
  onSelect
}: {
  timeline: Timeline
  selection: Selection
  step: Step
  colorOf: (item: string) => string | undefined
  onSelect: (next: Selection) => void
}) => {
  const scroller = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => {
    const box = scroller.current
    if (box) box.scrollLeft = box.scrollWidth
  }, [step])
  const { columns, width } = layOut(columnsOf(timeline, step), step)
  const xAt = new Map(columns.map((column) => [column.month.at, column.x]))
  const last = columns.at(-1)
  const chosenItem = selection.kind === 'item' ? selection.item : undefined
  const drawn = itemsIn(columns)
    .map((item): Drawn => ({
      item,
      color: colorOf(item),
      chosen: item === chosenItem ? 'chosen' : 'other'
    }))
    .toSorted(drawOrder)
  const faded = chosenItem ? styles.faded : undefined
  const pick = (item: string) => stopped(() => onSelect(toggled(selection, { kind: 'item', item })))
  const pointOf = (point: Stint[number]) => ({ x: xAt.get(point.at) ?? 0, y: yOf(point.rank) })
  const titleOf = (item: string) => timeline.items[item]?.title ?? ''
  const lines = drawn.flatMap(({ item, color, chosen }) =>
    stintsOf(
      columns.map((column) => column.month),
      item
    ).map((stint, at) => ({ item, color, chosen, stint, key: `${item}-${at}` }))
  )
  return (
    <div className={styles.scroll} ref={scroller}>
      <svg
        className={styles.chart}
        width={width}
        height={CHART_HEIGHT}
        viewBox={`0 0 ${width} ${CHART_HEIGHT}`}
        onClick={() => onSelect(NOW)}
      >
        {Array.from({ length: TOP }, (_, at) => (
          <text
            key={at}
            x={width - RANK_INSET}
            y={yOf(at + 1) + 3}
            textAnchor="end"
            className={styles.tick}
          >
            #{at + 1}
          </text>
        ))}
        {yearMarksOf(columns).map((mark) => (
          <g key={mark.year}>
            <line
              x1={mark.x}
              x2={mark.x}
              y1={PAD_TOP - COLUMN_OVERHANG}
              y2={CHART_HEIGHT - PAD_BOTTOM + 4}
              className={styles.grid}
            />
            {mark.labelled === 'labelled' && (
              <text
                x={mark.x + YEAR_INSET}
                y={CHART_HEIGHT - YEAR_BASELINE}
                className={classes(
                  styles.tick,
                  styles.year,
                  selection.kind === 'year' && selection.year === mark.year && styles.on
                )}
                onClick={stopped(() =>
                  onSelect(toggled(selection, { kind: 'year', year: mark.year }))
                )}
              >
                {mark.year}
              </text>
            )}
          </g>
        ))}
        {columns
          .filter((column) => column.month.quietness === 'heard')
          .map((column) => (
            <rect
              key={column.month.at}
              x={column.x - column.width / 2}
              y={PAD_TOP - COLUMN_OVERHANG}
              width={column.width}
              height={TOP * ROW + COLUMN_OVERHANG}
              className={classes(
                styles.column,
                columnChosen(selection, column.month.at) && styles.on
              )}
              onClick={stopped(() =>
                onSelect(toggled(selection, { kind: 'month', at: column.month.at }))
              )}
            >
              <title>{monthName(column.month.at)}</title>
            </rect>
          ))}
        <g className={faded}>
          {lines.map(({ color, chosen, stint, key }) => {
            const className = classes(color && styles.lit, chosen === 'chosen' && styles.chosen)
            return stint.length === 1 ? (
              <circle
                key={key}
                cx={pointOf(stint[0]).x}
                cy={pointOf(stint[0]).y}
                r={color ? LIT_DOT : GRAY_DOT}
                className={classes(styles.dot, className)}
                style={inked(color)}
              />
            ) : (
              <path
                key={key}
                d={curve(stint.map(pointOf))}
                className={classes(styles.line, className)}
                style={inked(color)}
              />
            )
          })}
        </g>
        <g className={faded}>
          {lines.flatMap(({ item, color, chosen, stint, key }) => {
            const end = stint.at(-1)!
            const atEdge = end.at === last?.month.at
            const named =
              atEdge ||
              chosen === 'chosen' ||
              (color !== undefined && stint.length >= NAMED_STINT_LENGTHS[step])
            if (!named) return []
            const spot = atEdge ? end : stint[Math.floor(stint.length / 2)]
            const { x, y } = pointOf(spot)
            return [
              <text
                key={key}
                x={atEdge ? x + NAME_GAP : x}
                y={atEdge ? y + 4 : y - NAME_LIFT}
                textAnchor={atEdge ? 'start' : 'middle'}
                className={classes(styles.name, chosen === 'chosen' && styles.chosen)}
                style={inked(color)}
                onClick={pick(item)}
              >
                {atEdge ? shortened(titleOf(item), EDGE_NAME_LENGTH) : titleOf(item)}
                <title>{titleOf(item)}</title>
              </text>
            ]
          })}
        </g>
      </svg>
    </div>
  )
}

const FactList = ({ facts }: { facts: Facts }) => (
  <dl className={styles.facts}>
    <dt>in the top 10</dt>
    <dd>
      {monthName(facts.first)} to {monthName(facts.last)}
    </dd>
    <dt>months in the top 10</dt>
    <dd>{facts.months}</dd>
    <dt>separate stints</dt>
    <dd>{facts.stints}</dd>
    <dt>best rank</dt>
    <dd>
      #{facts.best}, for {facts.atBest} {facts.atBest === 1 ? 'month' : 'months'}
    </dd>
    <dt>peak month</dt>
    <dd>{facts.peak ? monthName(facts.peak) : ''}</dd>
  </dl>
)

const Panel = ({
  kind,
  timeline,
  selection,
  onSelect
}: {
  kind: string
  timeline: Timeline
  selection: Selection
  onSelect: (next: Selection) => void
}) => {
  const focus = focusOf(timeline, selection)
  const counting = COUNTING_BY_KIND[kind] ?? PLAYS
  const chosenItem = selection.kind === 'item' ? selection.item : undefined
  return (
    <aside className={styles.panel}>
      {selection.kind !== 'now' && (
        <button
          type="button"
          className={styles.clear}
          aria-label="clear the selection"
          onClick={() => onSelect(NOW)}
        >
          ×
        </button>
      )}
      <h2 className={styles.heading} title={focus.label}>
        {focus.label}
      </h2>
      <ol className={styles.standings}>
        {focus.top.map((standing, rank) => {
          const item = timeline.items[standing.item]
          return (
            <li
              key={standing.item}
              className={classes(standing.item === chosenItem && styles.chosenRow)}
            >
              <button
                type="button"
                className={styles.pick}
                aria-label={`show ${item?.title ?? ''} on the chart`}
                onClick={() => onSelect(toggled(selection, { kind: 'item', item: standing.item }))}
              >
                <i className={styles.swatch} style={{ background: PALETTE[rank] }} />
                {rank + 1}
              </button>
              {item ? (
                <ItemLink href={`/log/${kind}/${item.slug}`}>{item.title}</ItemLink>
              ) : (
                <span />
              )}
              <span className={styles.plays}>
                {standing.plays.toFixed(counting.digits)} {counting.unit}
              </span>
            </li>
          )
        })}
      </ol>
      <div className={styles.story}>
        {chosenItem ? (
          <>
            <h2 className={styles.heading} title={timeline.items[chosenItem]?.title}>
              {timeline.items[chosenItem]?.title}
            </h2>
            <FactList facts={factsOf(timeline, chosenItem)} />
          </>
        ) : (
          <p className={styles.hint}>
            Pick a column for that month, a year for that year, or a name for its story. Esc or an
            empty spot clears.
          </p>
        )}
      </div>
    </aside>
  )
}

const writeParams = (timeline: Timeline, selection: Selection, step: Step) => {
  const params = new URLSearchParams(window.location.search)
  for (const key of Object.values(TIMELINE_PARAMS)) params.delete(key)
  for (const [key, value] of Object.entries(paramsOf(selection, step, timeline))) {
    params.set(key, value)
  }
  const search = params.toString()
  window.history.replaceState(null, '', `${window.location.pathname}${search ? `?${search}` : ''}`)
}

export const StepSwitch = ({
  timeline,
  params,
  className
}: {
  timeline: Timeline
  params: URLSearchParams
  className: string
}) => {
  const selection = selectionFrom(params, timeline)
  const step = stepFrom(params)
  return (
    <div className={className} role="group" aria-label="step">
      {STEPS.map((option) => (
        <button
          key={option}
          type="button"
          aria-pressed={option === step}
          onClick={() => writeParams(timeline, selection, option)}
        >
          {STEP_LABELS[option]}
        </button>
      ))}
    </div>
  )
}

export const TimelineChart = ({
  kind,
  timeline,
  params
}: {
  kind: string
  timeline: Timeline
  params: URLSearchParams
}) => {
  const selection = selectionFrom(params, timeline)
  const step = stepFrom(params)
  const focus = focusOf(timeline, selection)
  const colors = new Map(focus.top.map((standing, rank) => [standing.item, PALETTE[rank]]))
  const select = (next: Selection) => writeParams(timeline, next, step)
  useEffect(() => {
    const clearOnEscape = (event: KeyboardEvent) => {
      if (event.key === 'Escape') writeParams(timeline, NOW, stepFrom(params))
    }
    document.addEventListener('keydown', clearOnEscape)
    return () => document.removeEventListener('keydown', clearOnEscape)
  }, [timeline, params])
  return (
    <div className={styles.timeline}>
      <div className={styles.layout}>
        <Chart
          timeline={timeline}
          selection={selection}
          step={step}
          colorOf={(item) => colors.get(item)}
          onSelect={select}
        />
        <Panel kind={kind} timeline={timeline} selection={selection} onSelect={select} />
      </div>
    </div>
  )
}
