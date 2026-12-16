import type { MetadataRoute } from 'next'
import { KINDS_CRAWLERS_SKIP } from '../lib/log/crawling'
import { baseUrl } from './sitemap'

export default function robots(): MetadataRoute.Robots {
  return {
    rules: {
      userAgent: '*',
      allow: '/',
      disallow: KINDS_CRAWLERS_SKIP.map((kind) => `/log/${kind}/`)
    },
    sitemap: `${baseUrl}/sitemap.xml`
  }
}
