import type { Metadata } from 'next'
import { notFound } from 'next/navigation'
import { logPublic } from '../../../../../../lib/log/public-api'
import { isPublicKind, kindTitle } from '../../../../../../lib/log/present'
import { baseUrl } from '../../../../../sitemap'
import { KindListing } from '../../KindListing'

type Params = Promise<{ kind: string; page: string }>

const FIRST_NUMBERED_PAGE = 2

const pageOf = (page: string) => {
  const number = Number(page)
  return Number.isInteger(number) && number >= FIRST_NUMBERED_PAGE && String(number) === page
    ? number
    : undefined
}

export async function generateStaticParams() {
  return []
}

export async function generateMetadata({ params }: { params: Params }): Promise<Metadata> {
  const { kind, page } = await params
  const presentation = await logPublic.presentation()
  const number = pageOf(page)
  if (!isPublicKind(presentation, kind) || number === undefined) return {}
  const title = `${kindTitle(presentation, kind)} as ap saw them, page ${number}`
  return {
    metadataBase: new URL(baseUrl),
    title,
    openGraph: { title, type: 'website', url: `${baseUrl}/log/${kind}/page/${number}` }
  }
}

export default async function KindPageNumbered({ params }: { params: Params }) {
  const { kind, page } = await params
  const number = pageOf(page)
  if (number === undefined) notFound()
  return <KindListing kind={kind} page={number} />
}
