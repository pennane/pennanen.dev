import Link from 'next/link'
import { notFound } from 'next/navigation'
import { Suspense } from 'react'
import { Gap, Stack } from '../../../../components/Stack'
import { pagesOf } from '../../../../lib/log/paging'
import { isPublicKind, kindTitle, toListed } from '../../../../lib/log/present'
import { logPublic, type ListeningWant } from '../../../../lib/log/public-api'
import type { Presentation } from '../../../../lib/log/types'
import { Prose } from '../components/Prose'
import logStyles from '../components/log.module.css'
import { DefaultBoard, KindBrowser } from './KindBrowser'
import { listingPage } from './listing'
import { pageHref } from './Pager'

const listingBase = (kind: string) => `/log/${kind}`

const listeningWanted = (presentation: Presentation, kind: string): ListeningWant =>
  presentation.kinds[kind]?.listening ? 'listening' : 'none'

export const KindListing = async ({ kind, page }: { kind: string; page: number }) => {
  const presentation = await logPublic.presentation()
  if (!isPublicKind(presentation, kind)) notFound()
  const [{ items, sort }, tieredItems, counted] = await Promise.all([
    listingPage(presentation, kind, page),
    logPublic.tiered(kind),
    logPublic.kind(kind, listeningWanted(presentation, kind))
  ])
  const shown = counted.shown
  const pages = pagesOf(shown)
  if (page > pages) notFound()
  const title = kindTitle(presentation, kind)
  const description = presentation.kinds[kind]?.description.trim() ?? ''
  const tiered = tieredItems.map((item) => toListed(item, presentation))
  const base = listingBase(kind)
  const paging = { kind, base, page, pages }

  return (
    <Stack gap={Gap.large} alignItems="stretch">
      <nav className={logStyles.crumbs}>
        <Link href="/log">log</Link>
        <span className={logStyles.divider} aria-hidden>
          /
        </span>
        {page > 1 && (
          <>
            <Link href={pageHref(base, 1)}>{title}</Link>
            <span className={logStyles.divider} aria-hidden>
              /
            </span>
          </>
        )}
      </nav>
      <Stack gap={Gap.small}>
        <h1>{page > 1 ? `${title}, page ${page}` : title}</h1>
        {page === 1 && description && <Prose markdown={description} />}
      </Stack>
      {items.length === 0 && tiered.length === 0 ? (
        <p className={logStyles.empty}>Nothing here yet.</p>
      ) : (
        <Suspense
          fallback={
            <DefaultBoard
              items={items}
              tiered={tiered}
              sort={sort}
              shown={shown}
              paging={paging}
              timeline={counted.timeline}
              genres={counted.genres}
            />
          }
        >
          <KindBrowser
            items={items}
            tiered={tiered}
            sort={sort}
            shown={shown}
            paging={paging}
            timeline={counted.timeline}
            genres={counted.genres}
          />
        </Suspense>
      )}
      {counted.toRead > 0 && (
        <p className={logStyles.unsorted}>
          <Link href={`${base}/to-read`}>{counted.toRead} to read</Link>
        </p>
      )}
      {counted.untriaged > 0 && (
        <p className={logStyles.unsorted}>
          and {counted.untriaged} {title} still unsorted
        </p>
      )}
    </Stack>
  )
}
