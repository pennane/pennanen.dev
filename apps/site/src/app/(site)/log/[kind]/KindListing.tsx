import Link from 'next/link'
import { notFound } from 'next/navigation'
import { Suspense } from 'react'
import { Gap, Stack } from '../../../../components/Stack'
import { pagesOf } from '../../../../lib/log/paging'
import { isPublicKind, kindTitle, toListed } from '../../../../lib/log/present'
import { logPublic, type ListeningWant, type Reach } from '../../../../lib/log/public-api'
import type { Presentation } from '../../../../lib/log/types'
import { Prose } from '../components/Prose'
import logStyles from '../components/log.module.css'
import { DefaultBoard, KindBrowser } from './KindBrowser'
import { pageHref } from './Pager'
import styles from './kind.module.css'

export const reachBase = (kind: string, reach: Reach) =>
  reach === 'listed' ? `/log/${kind}` : `/log/${kind}/every`

const ReachSwitch = ({
  kind,
  reach,
  counts
}: {
  kind: string
  reach: Reach
  counts: Record<Reach, number>
}) => (
  <nav className={styles.switch} aria-label="which">
    <Link href={reachBase(kind, 'listed')} aria-current={reach === 'listed' ? 'page' : undefined}>
      listed {counts.listed}
    </Link>
    <Link href={reachBase(kind, 'every')} aria-current={reach === 'every' ? 'page' : undefined}>
      all {counts.every}
    </Link>
  </nav>
)

const listeningWanted = (presentation: Presentation, kind: string, reach: Reach): ListeningWant =>
  reach === 'listed' && presentation.kinds[kind]?.listening ? 'listening' : 'none'

export const KindListing = async ({
  kind,
  page,
  reach
}: {
  kind: string
  page: number
  reach: Reach
}) => {
  const presentation = await logPublic.presentation()
  if (!isPublicKind(presentation, kind)) notFound()
  const [listed, tieredItems, counted] = await Promise.all([
    logPublic.items(kind, page, reach),
    logPublic.tiered(kind, reach),
    logPublic.kind(kind, listeningWanted(presentation, kind, reach))
  ])
  const counts: Record<Reach, number> = { listed: counted.shown, every: counted.every }
  const shown = counts[reach]
  const pages = pagesOf(shown)
  if (page > pages) notFound()
  const title = kindTitle(presentation, kind)
  const description = presentation.kinds[kind]?.description.trim() ?? ''
  const items = listed.map((item) => toListed(item, presentation))
  const tiered = tieredItems.map((item) => toListed(item, presentation))
  const base = reachBase(kind, reach)
  const paging = { kind, reach, base, page, pages }
  const heading = reach === 'listed' ? title : `all ${title}`
  const reachSwitch = counts.every > counts.listed && (
    <ReachSwitch kind={kind} reach={reach} counts={counts} />
  )

  return (
    <Stack gap={Gap.large} alignItems="stretch">
      <nav className={logStyles.crumbs}>
        <Link href="/log">log</Link>
        <span className={logStyles.divider} aria-hidden>
          /
        </span>
        {page > 1 && (
          <>
            <Link href={pageHref(base, 1)}>{heading}</Link>
            <span className={logStyles.divider} aria-hidden>
              /
            </span>
          </>
        )}
      </nav>
      <Stack gap={Gap.small}>
        <h1>{page > 1 ? `${heading}, page ${page}` : heading}</h1>
        {page === 1 && reach === 'listed' && description && <Prose markdown={description} />}
      </Stack>
      {items.length === 0 && tiered.length === 0 ? (
        <>
          {reachSwitch}
          <p className={logStyles.empty}>Nothing here yet.</p>
        </>
      ) : (
        <Suspense
          fallback={
            <DefaultBoard
              items={items}
              tiered={tiered}
              shown={shown}
              paging={paging}
              timeline={counted.timeline}
              genres={counted.genres}
              reachSwitch={reachSwitch}
            />
          }
        >
          <KindBrowser
            items={items}
            tiered={tiered}
            shown={shown}
            paging={paging}
            timeline={counted.timeline}
            genres={counted.genres}
            reachSwitch={reachSwitch}
          />
        </Suspense>
      )}
      {counted.untriaged > 0 && (
        <p className={logStyles.unsorted}>
          and {counted.untriaged} {title} still unsorted
        </p>
      )}
    </Stack>
  )
}
