import { requireAdmin } from '../../../lib/admin/require-admin'
import { logAdmin } from '../../../lib/log/admin-api'
import type { ItemView, Kind } from '../../../lib/log/types'
import { matchCatalogueOf } from '../_queue/catalogue'
import { QueueHeader } from '../_queue/card'
import styles from '../_queue/queue.module.css'
import { placingOf, toRanked } from '../_queue/placing'
import { byOrder, toCard } from '../_queue/toCard'
import { STEAM_SYNC, IGDB_MATCH } from '../../../lib/log/syncs'
import { Triage, type KindQueue } from './Triage'

export const dynamic = 'force-dynamic'

const UNTRIAGED = 'untriaged'
const GAME = 'game'
const BOOK = 'book'

type SearchParams = Promise<Record<string, string | string[] | undefined>>

const single = (value: string | string[] | undefined) =>
  typeof value === 'string' ? value : undefined

const queueOf = async (kind: Kind) => {
  const [untriaged, needingMatch] = await Promise.all([
    kind.statuses.includes(UNTRIAGED) ? logAdmin.items({ kind: kind.name, status: UNTRIAGED }) : [],
    matchCatalogueOf(kind) ? logAdmin.items({ kind: kind.name, needs: 'match' }) : []
  ])
  return { kind, untriaged, needingMatch }
}

const versionsWithoutPlace = async (kind: Kind, untriaged: ItemView[]) =>
  kind.name === BOOK
    ? (
        await Promise.all(
          untriaged.map(async (item) =>
            placingOf(await logAdmin.bookEdition(item.id), item.id) === 'tier-only' ? [item.id] : []
          )
        )
      ).flat()
    : []

export default async function TriagePage({ searchParams }: { searchParams: SearchParams }) {
  await requireAdmin()
  const params = await searchParams
  const queues = await Promise.all((await logAdmin.kinds()).map(queueOf))
  const withWork = queues.filter((q) => q.untriaged.length + q.needingMatch.length > 0)
  const chosen = withWork.find((q) => q.kind.name === single(params.kind)) ?? withWork[0]
  const kindQueues: KindQueue[] = withWork.map((q) => ({
    kind: q.kind.name,
    untriaged: q.untriaged.length,
    needingMatch: q.needingMatch.length
  }))

  if (!chosen)
    return (
      <div className={styles.queue}>
        <QueueHeader current="triage" />
        <p className={styles.empty}>Nothing left to triage.</p>
      </div>
    )

  const { kind } = chosen
  const isGame = kind.name === GAME
  const [entries, withoutPlace, steamSync, matchSync] = await Promise.all([
    logAdmin.rankedEntries(kind.name),
    versionsWithoutPlace(kind, chosen.untriaged),
    isGame ? logAdmin.syncReport(STEAM_SYNC).catch(() => undefined) : undefined,
    isGame ? logAdmin.syncReport(IGDB_MATCH).catch(() => undefined) : undefined
  ])

  return (
    <Triage
      key={kind.name}
      kind={kind}
      kindQueues={kindQueues}
      cards={[
        ...chosen.untriaged.map((item) => toCard(kind, 'untriaged', item)).sort(byOrder),
        ...chosen.needingMatch.map((item) => toCard(kind, 'match', item)).sort(byOrder)
      ]}
      ranked={toRanked(kind, entries)}
      versionsWithoutPlace={withoutPlace}
      steamSync={steamSync}
      matchSync={matchSync}
    />
  )
}
