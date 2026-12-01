import { requireAdmin } from '../../../lib/admin/require-admin'
import { logAdmin } from '../../../lib/log/admin-api'
import type { Kind } from '../../../lib/log/types'
import { QueueHeader } from '../_queue/card'
import { toRanked } from '../_queue/placing'
import styles from '../_queue/queue.module.css'
import { toGameCard } from '../_queue/toCard'
import { Rate, type KindQueue } from './Rate'

export const dynamic = 'force-dynamic'

type SearchParams = Promise<Record<string, string | string[] | undefined>>

const single = (value: string | string[] | undefined) =>
  typeof value === 'string' ? value : undefined

const CARDS_PER_VISIT = 50

const NEEDS_SCORE = { needs: 'score' }

const queueOf = async (kind: Kind) => ({
  kind,
  count: await logAdmin.countItems({ kind: kind.name, ...NEEDS_SCORE })
})

export default async function RatePage({ searchParams }: { searchParams: SearchParams }) {
  await requireAdmin()
  const params = await searchParams
  const queues = await Promise.all((await logAdmin.kinds()).map(queueOf))
  const withWork = queues.filter((q) => q.count > 0)
  const chosen = withWork.find((q) => q.kind.name === single(params.kind)) ?? withWork[0]

  if (!chosen)
    return (
      <div className={styles.queue}>
        <QueueHeader current="rate" />
        <p className={styles.empty}>Everything has a score.</p>
      </div>
    )

  const { kind, count } = chosen
  const kindQueues: KindQueue[] = withWork.map((q) => ({ kind: q.kind.name, count: q.count }))
  const [items, entries] = await Promise.all([
    logAdmin.items({ kind: kind.name, ...NEEDS_SCORE, limit: String(CARDS_PER_VISIT) }),
    logAdmin.rankedEntries(kind.name)
  ])
  return (
    <Rate
      key={kind.name}
      kind={kind}
      kindQueues={kindQueues}
      cards={items.map(toGameCard)}
      total={count}
      ranked={toRanked(kind, entries)}
    />
  )
}
