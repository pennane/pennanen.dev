import type { NextConfig } from 'next'
import createMDX from '@next/mdx'
import rehypeHighlight from 'rehype-highlight'
import remarkFrontmatter from 'remark-frontmatter'
import remarkMdxFrontmatter from 'remark-mdx-frontmatter'
import rehypeAutolinkHeadings from 'rehype-autolink-headings'
import rehypeSlug from 'rehype-slug'
import remarkMdxImages from 'remark-mdx-images'

const logImagesURL = (() => {
  const value = process.env.LOG_IMAGES_URL
  if (!value) throw new Error('LOG_IMAGES_URL is not set')
  return value.replace(/\/$/, '')
})()

const nextConfig: NextConfig = {
  pageExtensions: ['md', 'mdx', 'ts', 'tsx'],
  env: { LOG_IMAGES_URL: logImagesURL },
  redirects: async () => [
    { source: '/log/images/:name', destination: `${logImagesURL}/:name`, permanent: false },
    { source: '/log/:kind/every/:rest*', destination: '/log/:kind', permanent: true }
  ],
  eslint: { ignoreDuringBuilds: true },
  outputFileTracingIncludes: {
    '/log/[kind]/[slug]/*': [
      './public/fonts/Inter-{Regular,Medium,Bold}.ttf',
      './public/icons/icon-white-128.png',
      './public/images/metabg.png'
    ]
  },
  webpack: (config, { isServer, dev }) => {
    config.module.rules.push({
      test: /\.mp4$/,
      type: 'asset/resource',
      generator: {
        filename: 'static/media/[name].[hash][ext]',
        // Server builds write under .next/server, but only .next/static is served.
        // Same offsets as Next's own image loader.
        outputPath: isServer ? (dev ? '../' : '../../') : '',
        publicPath: '/_next/'
      }
    })
    return config
  }
}

const withMDX = createMDX({
  options: {
    rehypePlugins: [rehypeHighlight, rehypeSlug, [rehypeAutolinkHeadings, { behavior: 'append' }]],
    remarkPlugins: [remarkFrontmatter, [remarkMdxFrontmatter, { name: 'matter' }], remarkMdxImages]
  }
})

export default withMDX(nextConfig)
