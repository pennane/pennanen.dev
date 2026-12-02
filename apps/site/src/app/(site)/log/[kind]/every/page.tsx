import type { Metadata } from 'next'
import { logPublic } from '../../../../../lib/log/public-api'
import { isPublicKind, kindTitle, publicKinds } from '../../../../../lib/log/present'
import { baseUrl } from '../../../../sitemap'
import { KindListing } from '../KindListing'

type Params = Promise<{ kind: string }>

export const dynamicParams = false

export async function generateStaticParams() {
  return publicKinds(await logPublic.presentation()).map((kind) => ({ kind }))
}

export async function generateMetadata({ params }: { params: Params }): Promise<Metadata> {
  const { kind } = await params
  const presentation = await logPublic.presentation()
  if (!isPublicKind(presentation, kind)) return {}
  const title = `all ${kindTitle(presentation, kind)} as ap saw them`
  return {
    metadataBase: new URL(baseUrl),
    title,
    openGraph: { title, type: 'website', url: `${baseUrl}/log/${kind}/every` }
  }
}

export default async function EveryOfKindPage({ params }: { params: Params }) {
  const { kind } = await params
  return <KindListing kind={kind} page={1} reach="every" />
}
