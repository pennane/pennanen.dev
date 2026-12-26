import { crawlersSkip } from '../lib/log/crawling'
import { itemPath, kindsWithListPage, publicKinds } from '../lib/log/present'
import { logPublic } from '../lib/log/public-api'
import { getProjects } from '../lib/projects'
import { getBlogPosts } from './(site)/entries/lib'
import { parseDateString } from './(site)/lib'

export const baseUrl = 'https://pennanen.dev'

export const dynamic = 'force-dynamic'

const formatDateForSitemap = (date: Date | null | undefined) => {
  if (!date) return undefined
  return date.toISOString().split('T')[0]
}

export default async function sitemap() {
  const entries = getBlogPosts().map((post) => ({
    url: `${baseUrl}/entries/${post.slug}`,
    lastModified: formatDateForSitemap(parseDateString(post.metadata.date))
  }))

  const projects = (await getProjects()).map((project) => ({
    url: `${baseUrl}/${project.id}`,
    lastModified: formatDateForSitemap(project.date)
  }))

  const presentation = await logPublic.presentation()
  const kinds = publicKinds(presentation)
  const listedKinds = kindsWithListPage(presentation)

  const logItems = (
    await Promise.all(
      kinds.filter((kind) => !crawlersSkip(kind)).map((kind) => logPublic.items(kind))
    )
  )
    .flat()
    .map((item) => ({
      url: `${baseUrl}${itemPath(item)}`,
      lastModified: formatDateForSitemap(new Date(item.updatedAt))
    }))

  const withReadingList = (
    await Promise.all(
      listedKinds.map(async (kind) => ({ kind, counted: await logPublic.kind(kind) }))
    )
  ).filter(({ counted }) => counted.toRead > 0)

  const logRoutes = [
    '/log',
    ...listedKinds.map((kind) => `/log/${kind}`),
    ...withReadingList.map(({ kind }) => `/log/${kind}/to-read`)
  ]

  const routes = ['', '/uncurated', '/entries', '/projects', ...logRoutes].map((route) => ({
    url: `${baseUrl}${route}`,
    lastModified: formatDateForSitemap(new Date())
  }))

  return [...routes, ...entries, ...projects, ...logItems]
}
