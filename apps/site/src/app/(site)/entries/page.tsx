import { JsonLd } from '../../../components/JsonLd'
import { ItemGroups } from '../../../components/ProjectGroups'
import { Gap, Stack } from '../../../components/Stack'
import { generateEntriesListingJsonLd } from '../../../lib/json-ld'
import { BlogLink } from './components/BlogLink'
import { getBlogPosts } from './lib'
import styles from './page.module.css'

export default function Blog() {
  const posts = getBlogPosts()
  const jsonLd = generateEntriesListingJsonLd(posts)

  return (
    <Stack className={styles.page} gap={Gap.xLarge} alignItems="stretch">
      <h1>{'quick write-ups'}</h1>
      <ItemGroups
        items={posts}
        getDate={(x) => x.metadata.date}
        render={(post) => <BlogLink post={post} key={post.slug} />}
      />
      <JsonLd object={jsonLd} />
    </Stack>
  )
}
