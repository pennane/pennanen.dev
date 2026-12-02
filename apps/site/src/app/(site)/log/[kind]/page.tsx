import type { Metadata } from 'next'
import { logPublic } from '../../../../lib/log/public-api'
import { isPublicKind, publicKinds } from '../../../../lib/log/present'
import { baseUrl } from '../../../sitemap'
import { kindOverview } from '../components/overview'
import { kindSummary } from '../components/summaries'
import { KindListing } from './KindListing'

type Params = Promise<{ kind: string }>

export const dynamicParams = false

export async function generateStaticParams() {
  return publicKinds(await logPublic.presentation()).map((kind) => ({ kind }))
}

export async function generateMetadata({ params }: { params: Params }): Promise<Metadata> {
  const { kind } = await params
  const presentation = await logPublic.presentation()
  if (!isPublicKind(presentation, kind)) return {}
  const overview = await kindOverview(presentation, kind)
  const title = `${overview.title} as ap saw them`
  const description = kindSummary(presentation, overview)
  return {
    metadataBase: new URL(baseUrl),
    title,
    description,
    openGraph: { title, description, type: 'website', url: `${baseUrl}/log/${kind}` },
    twitter: { card: 'summary_large_image', title, description }
  }
}

export default async function KindPage({ params }: { params: Params }) {
  const { kind } = await params
  return <KindListing kind={kind} page={1} reach="listed" />
}
