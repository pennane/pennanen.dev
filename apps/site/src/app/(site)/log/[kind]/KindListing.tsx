import Link from 'next/link'
import { notFound } from 'next/navigation'
import { Suspense } from 'react'
import { Gap, Stack } from '../../../../components/Stack'
import { LISTED_AT_MOST, logPublic } from '../../../../lib/log/public-api'
import { isPublicKind, kindTitle, toListed } from '../../../../lib/log/present'
import { Prose } from '../components/Prose'
import logStyles from '../components/log.module.css'
import { DefaultBoard, KindBrowser } from './KindBrowser'
import { pageHref } from './Pager'

export const pagesOf = (shown: number) => Math.max(1, Math.ceil(shown / LISTED_AT_MOST))

export const KindListing = async ({ kind, page }: { kind: string; page: number }) => {
  const presentation = await logPublic.presentation()
  if (!isPublicKind(presentation, kind)) notFound()
  const [listed, tieredItems, { shown, untriaged }] = await Promise.all([
    logPublic.items(kind, page),
    logPublic.tiered(kind),
    logPublic.kind(kind)
  ])
  const pages = pagesOf(shown)
  if (page > pages) notFound()
  const title = kindTitle(presentation, kind)
  const description = presentation.kinds[kind]?.description.trim() ?? ''
  const items = listed.map((item) => toListed(item, presentation))
  const tiered = tieredItems.map((item) => toListed(item, presentation))
  const paging = { kind, page, pages }

  return (
    <Stack gap={Gap.large} alignItems="stretch">
      <nav className={logStyles.crumbs}>
        <Link href="/log">log</Link>
        <span aria-hidden>/</span>
        {page > 1 && (
          <>
            <Link href={pageHref(kind, 1)}>{title}</Link>
            <span aria-hidden>/</span>
          </>
        )}
      </nav>
      <h1>{page > 1 ? `${title}, page ${page}` : title}</h1>
      {page === 1 && description && <Prose markdown={description} />}
      {items.length === 0 && tiered.length === 0 ? (
        <p className={logStyles.empty}>Nothing here yet.</p>
      ) : (
        <Suspense
          fallback={<DefaultBoard items={items} tiered={tiered} shown={shown} paging={paging} />}
        >
          <KindBrowser items={items} tiered={tiered} shown={shown} paging={paging} />
        </Suspense>
      )}
      {untriaged > 0 && (
        <p className={logStyles.unsorted}>
          and {untriaged} {title} still unsorted
        </p>
      )}
    </Stack>
  )
}
