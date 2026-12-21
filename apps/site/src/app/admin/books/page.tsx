import { requireAdmin } from '../../../lib/admin/require-admin'
import { logAdmin } from '../../../lib/log/admin-api'
import { QueueHeader } from '../_queue/card'
import styles from '../_queue/queue.module.css'
import { Books } from './Books'

export const dynamic = 'force-dynamic'

export default async function BooksPage() {
  await requireAdmin()
  const [held, unclear, unchecked] = await Promise.all([
    logAdmin.heldBooks(),
    logAdmin.unclearAuthors(),
    logAdmin.uncheckedTitles()
  ])
  return (
    <div className={styles.queue}>
      <QueueHeader current="books" count={held.length + unclear.length + unchecked.length} />
      <Books held={held} unclear={unclear} unchecked={unchecked} />
    </div>
  )
}
