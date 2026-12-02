import { chunksOf } from '../../../../../../lib/log/paging'
import { isPublicKind, toListed } from '../../../../../../lib/log/present'
import { logPublic, REACHES, type Reach } from '../../../../../../lib/log/public-api'

type Params = Promise<{ kind: string; reach: string; chunk: string }>

export const dynamic = 'force-static'

export async function generateStaticParams() {
  return []
}

const notFound = () => new Response(null, { status: 404 })

const reachOf = (text: string): Reach | undefined => REACHES.find((reach) => reach === text)

const chunkOf = (text: string) => {
  const number = Number(text)
  return Number.isInteger(number) && number >= 0 && String(number) === text ? number : undefined
}

const COUNTED: Record<Reach, 'shown' | 'every'> = { listed: 'shown', every: 'every' }

export async function GET(_request: Request, { params }: { params: Params }) {
  const { kind, reach: reachText, chunk: chunkText } = await params
  const presentation = await logPublic.presentation()
  const reach = reachOf(reachText)
  const chunk = chunkOf(chunkText)
  if (!isPublicKind(presentation, kind) || !reach || chunk === undefined) return notFound()
  const counted = await logPublic.kind(kind)
  if (chunk >= chunksOf(counted[COUNTED[reach]])) return notFound()
  const items = await logPublic.chunk(kind, reach, chunk)
  return Response.json(items.map((item) => toListed(item, presentation)))
}
