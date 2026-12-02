import { useEffect, useState } from 'react'
import { chunksOf } from '../../../../lib/log/paging'
import type { ListedItem } from '../../../../lib/log/present'
import type { Reach } from '../../../../lib/log/public-api'

export type Scope = 'page' | 'every'

const loads = new Map<string, Promise<ListedItem[]>>()

const chunkHref = (kind: string, reach: Reach, chunk: number) =>
  `/api/log/${encodeURIComponent(kind)}/${reach}/${chunk}`

const fetchChunk = async (href: string): Promise<ListedItem[]> => {
  const response = await fetch(href)
  if (!response.ok) throw new Error(`${href} answered ${response.status}`)
  return (await response.json()) as ListedItem[]
}

const onceEach = (items: ListedItem[]) => [
  ...new Map(items.map((item) => [item.slug, item])).values()
]

const loadEvery = (kind: string, reach: Reach, count: number) => {
  const key = `${kind}/${reach}`
  const known = loads.get(key)
  if (known) return known
  const chunks = Array.from({ length: chunksOf(count) }, (_, chunk) =>
    fetchChunk(chunkHref(kind, reach, chunk))
  )
  const load = Promise.all(chunks).then((loaded) => onceEach(loaded.flat()))
  load.catch(() => loads.delete(key))
  loads.set(key, load)
  return load
}

export const useEveryItem = (kind: string, reach: Reach, count: number, scope: Scope) => {
  const [every, setEvery] = useState<ListedItem[]>()
  useEffect(() => {
    if (scope === 'page') return
    const left = new AbortController()
    loadEvery(kind, reach, count)
      .then((items) => left.signal.aborted || setEvery(items))
      .catch(() => undefined)
    return () => left.abort()
  }, [kind, reach, count, scope])
  return every
}
