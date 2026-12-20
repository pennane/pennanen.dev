import { MOST_CHUNKS } from '../../../../../lib/log/paging'
import { isPublicKind, toListed } from '../../../../../lib/log/present'
import { logPublic } from '../../../../../lib/log/public-api'

type Params = Promise<{ kind: string; chunk: string }>

export const dynamic = 'force-static'

export async function generateStaticParams() {
  return []
}

const notFound = () => new Response(null, { status: 404 })

const chunkOf = (text: string) => {
  const number = Number(text)
  return Number.isInteger(number) && number >= 0 && String(number) === text ? number : undefined
}

export async function GET(_request: Request, { params }: { params: Params }) {
  const { kind, chunk: chunkText } = await params
  const presentation = await logPublic.presentation()
  const chunk = chunkOf(chunkText)
  if (!isPublicKind(presentation, kind) || chunk === undefined || chunk >= MOST_CHUNKS) {
    return notFound()
  }
  const items = await logPublic.chunk(kind, chunk)
  if (items.length === 0) return notFound()
  return Response.json(items.map((item) => toListed(item, presentation)))
}
