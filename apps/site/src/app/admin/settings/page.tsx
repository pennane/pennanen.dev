import Link from 'next/link'
import { requireAdmin } from '../../../lib/admin/require-admin'
import { logAdmin } from '../../../lib/log/admin-api'
import { QueueHeader } from '../_queue/card'
import styles from '../_queue/queue.module.css'
import { AxesForm, KindOrderForm, KindSettingsForm, TagTitlesForm } from './Settings'
import { SourcesForm } from './Sources'

export const dynamic = 'force-dynamic'

const NEVER_SHOWABLE = ['untriaged']

export default async function SettingsPage({
  searchParams
}: {
  searchParams: Promise<{ spotify?: string; kind?: string }>
}) {
  await requireAdmin()
  const { spotify: spotifyOutcome, kind: chosenKind } = await searchParams
  const [kinds, presentation, syncReports, spotifyConnection, tags] = await Promise.all([
    logAdmin.kinds(),
    logAdmin.settings(),
    logAdmin.syncReports(),
    logAdmin.spotifyConnection(),
    logAdmin.tagsInUse()
  ])
  const kind = kinds.find((k) => k.name === chosenKind) ?? kinds[0]
  const tagsInUse = [...new Set([...tags, ...Object.keys(presentation.tagTitles)])].sort()

  return (
    <div className={styles.queue}>
      <QueueHeader current="settings" />
      <AxesForm initial={presentation.axes} readables={presentation.readables} />
      <KindOrderForm initial={presentation.kindOrder} />
      <nav className={styles.filters}>
        {kinds.map((k) => (
          <Link
            key={k.name}
            href={`?kind=${encodeURIComponent(k.name)}`}
            scroll={false}
            className={styles.filter}
            aria-current={k.name === kind?.name}
          >
            {k.name}
          </Link>
        ))}
      </nav>
      {kind && (
        <KindSettingsForm
          key={kind.name}
          kind={kind.name}
          statuses={kind.statuses.filter((s) => !NEVER_SHOWABLE.includes(s))}
          axes={presentation.axes}
          rankedAxis={kind.rankedAxis}
          fields={presentation.fields[kind.name] ?? []}
          bandWindows={presentation.bandWindows}
          initial={presentation.kinds[kind.name]}
        />
      )}
      <TagTitlesForm tags={tagsInUse} initial={presentation.tagTitles} />
      <SourcesForm
        reports={syncReports}
        spotifyConnection={spotifyConnection}
        spotifyOutcome={spotifyOutcome}
      />
    </div>
  )
}
