import { createHash, timingSafeEqual } from 'crypto'
import { revalidateTag } from 'next/cache'
import { after } from 'next/server'
import { z } from 'zod'
import { requiredEnv } from '../../../lib/log/env'
import { kindsWithListPage } from '../../../lib/log/present'
import { LOG_CACHE_TAG, logPublic } from '../../../lib/log/public-api'

const bodySchema = z.object({ tags: z.array(z.string().min(1)).min(1) })

const digest = (text: string) => createHash('sha256').update(text).digest()

const carriesSecret = (request: Request) => {
  const expected = `Bearer ${requiredEnv('REVALIDATE_SECRET')}`
  const given = request.headers.get('authorization') ?? ''
  return timingSafeEqual(digest(given), digest(expected))
}

const warmLog = async (origin: string) => {
  const kinds = kindsWithListPage(await logPublic.presentation())
  const paths = ['/log', ...kinds.map((kind) => `/log/${kind}`)]
  await Promise.allSettled(paths.map((path) => fetch(origin + path)))
}

export async function POST(request: Request) {
  if (!carriesSecret(request)) {
    return Response.json({ error: 'unauthorized' }, { status: 401 })
  }
  const body = bodySchema.safeParse(await request.json().catch(() => null))
  if (!body.success) {
    return Response.json({ error: 'expected {"tags":["…"]}' }, { status: 400 })
  }
  body.data.tags.forEach((tag) => revalidateTag(tag))
  if (body.data.tags.includes(LOG_CACHE_TAG)) after(() => warmLog(new URL(request.url).origin))
  return Response.json({ revalidated: body.data.tags })
}
