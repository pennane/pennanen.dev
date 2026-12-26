import { useEffect, useState } from 'react'
import { chunksOf, ITEMS_PER_CHUNK, MOST_CHUNKS } from '../../../../lib/log/paging'
import type { ListedItem } from '../../../../lib/log/present'

export type Scope = 'page' | 'every'

export type EveryItem =
  | { state: 'waiting' }
  | { state: 'loading' }
  | { state: 'loaded'; items: ListedItem[] }
  | { state: 'failed'; retry: () => void }

type Loads = Map<string, Promise<ListedItem[]>>

const loads: Loads = new Map()

const firstLoads: Loads = new Map()

const NOT_FOUND = 404

const ASKS_PER_CHUNK = 3

const ASK_AGAIN_AFTER_MS = 1_000

const chunkHref = (kind: string, chunk: number) => `/api/log/${encodeURIComponent(kind)}/${chunk}`

const pause = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms))

const askChunk = async (href: string): Promise<ListedItem[]> => {
  const response = await fetch(href)
  if (response.status === NOT_FOUND) return []
  if (!response.ok) throw new Error(`${href} answered ${response.status}`)
  return (await response.json()) as ListedItem[]
}

const fetchChunk = async (kind: string, chunk: number, asked = 1): Promise<ListedItem[]> => {
  try {
    return await askChunk(chunkHref(kind, chunk))
  } catch (error) {
    if (asked >= ASKS_PER_CHUNK) throw error
    await pause(ASK_AGAIN_AFTER_MS * asked)
    return fetchChunk(kind, chunk, asked + 1)
  }
}

const isFull = (chunk: ListedItem[] | undefined) => chunk?.length === ITEMS_PER_CHUNK

const onceEach = (items: ListedItem[]) => [
  ...new Map(items.map((item) => [item.slug, item])).values()
]

const fetchEvery = async (kind: string, count: number) => {
  const expected = Math.min(Math.max(1, chunksOf(count)), MOST_CHUNKS)
  const loaded = await Promise.all(
    Array.from({ length: expected }, (_, chunk) => fetchChunk(kind, chunk))
  )
  while (isFull(loaded.at(-1)) && loaded.length < MOST_CHUNKS) {
    loaded.push(await fetchChunk(kind, loaded.length))
  }
  return onceEach(loaded.flat())
}

const loadOnce = (into: Loads, kind: string, fetchItems: () => Promise<ListedItem[]>) => {
  const known = into.get(kind)
  if (known) return known
  const load = fetchItems()
  load.catch(() => into.delete(kind))
  into.set(kind, load)
  return load
}

const loadEvery = (kind: string, count: number) =>
  loadOnce(loads, kind, () => fetchEvery(kind, count))

const loadKnownOrFirst = (kind: string) =>
  loads.get(kind) ?? loadOnce(firstLoads, kind, () => fetchChunk(kind, 0))

export const useEveryItem = (kind: string, count: number, scope: Scope): EveryItem => {
  const [every, setEvery] = useState<EveryItem>({ state: 'waiting' })
  const [attempt, setAttempt] = useState(0)
  useEffect(() => {
    if (scope === 'page') return
    const left = new AbortController()
    const settle = (next: EveryItem) => left.signal.aborted || setEvery(next)
    settle({ state: 'loading' })
    loadEvery(kind, count)
      .then((items) => settle({ state: 'loaded', items }))
      .catch(() => settle({ state: 'failed', retry: () => setAttempt((n) => n + 1) }))
    return () => left.abort()
  }, [kind, count, scope, attempt])
  return every
}

export type ViewedItems =
  { state: 'loading' } | { state: 'loaded'; items: ListedItem[] } | { state: 'failed' }

export const useViewedItems = (kind: string): ViewedItems => {
  const [viewed, setViewed] = useState<ViewedItems>({ state: 'loading' })
  useEffect(() => {
    const left = new AbortController()
    const settle = (next: ViewedItems) => left.signal.aborted || setViewed(next)
    settle({ state: 'loading' })
    loadKnownOrFirst(kind)
      .then((items) => settle({ state: 'loaded', items }))
      .catch(() => settle({ state: 'failed' }))
    return () => left.abort()
  }, [kind])
  return viewed
}
