import type { Metadata } from 'next'
import Link from 'next/link'
import { notFound } from 'next/navigation'
import { Gap, Stack } from '../../../../../components/Stack'
import {
  firstYearOf,
  isPublicKind,
  kindTitle,
  namedPath,
  titleLinesOf
} from '../../../../../lib/log/present'
import { logPublic, type WantedBook } from '../../../../../lib/log/public-api'
import { baseUrl } from '../../../../sitemap'
import logStyles from '../../components/log.module.css'
import { NamedList } from '../[slug]/BookTitles'
import styles from './toRead.module.css'
import { ItemLink } from '../../components/ItemLink'

type Params = Promise<{ kind: string }>

export async function generateStaticParams() {
  return []
}

const readingListTitle = (kindName: string) => `${kindName} to read`

export async function generateMetadata({ params }: { params: Params }): Promise<Metadata> {
  const { kind } = await params
  const [presentation, wanted] = await Promise.all([
    logPublic.presentation(),
    logPublic.toRead(kind)
  ])
  if (wanted === undefined) return {}
  const title = readingListTitle(kindTitle(presentation, kind))
  return {
    metadataBase: new URL(baseUrl),
    title,
    openGraph: { title, type: 'website', url: `${baseUrl}/log/${kind}/to-read` }
  }
}

const WantedRow = ({ book }: { book: WantedBook }) => {
  const lines = titleLinesOf(book.fields)
  const year = firstYearOf(book.fields)
  const authors = book.by.map((name) => ({ ...name, kind: 'author' }))
  return (
    <li className={styles.row}>
      <span className={styles.heading}>{lines.heading}</span>
      {lines.english && <span className={styles.titleLine}>{lines.english}</span>}
      {lines.original && <span className={styles.titleLine}>{lines.original}</span>}
      {(authors.length > 0 || year !== undefined) && (
        <span className={styles.meta}>
          {authors.length > 0 && <NamedList names={authors} />}
          {authors.length > 0 && year !== undefined && ' · '}
          {year}
        </span>
      )}
      {book.known && (
        <span className={styles.meta}>
          another version is read:{' '}
          <ItemLink href={namedPath({ kind: book.known.kind, slug: book.known.slug })}>
            {book.known.title}
          </ItemLink>
        </span>
      )}
    </li>
  )
}

export default async function ToReadPage({ params }: { params: Params }) {
  const { kind } = await params
  const [presentation, wanted] = await Promise.all([
    logPublic.presentation(),
    logPublic.toRead(kind)
  ])
  if (wanted === undefined) notFound()
  const title = kindTitle(presentation, kind)
  return (
    <Stack gap={Gap.large} alignItems="stretch">
      <nav className={logStyles.crumbs}>
        <Link href="/log">log</Link>
        <span className={logStyles.divider} aria-hidden>
          /
        </span>
        {isPublicKind(presentation, kind) && (
          <>
            <Link href={`/log/${kind}`}>{title}</Link>
            <span className={logStyles.divider} aria-hidden>
              /
            </span>
          </>
        )}
      </nav>
      <h1>{readingListTitle(title)}</h1>
      {wanted.length === 0 ? (
        <p className={logStyles.empty}>nothing to read right now</p>
      ) : (
        <ul className={styles.list}>
          {wanted.map((book, i) => (
            <WantedRow key={`${book.fields.title}-${i}`} book={book} />
          ))}
        </ul>
      )}
    </Stack>
  )
}
