import { MetaItem, MetaLine } from '../../../../../components/MetaLine'
import { Stack } from '../../../../../components/Stack'
import { firstYearOf, listField, namedPath, titleLinesOf } from '../../../../../lib/log/present'
import type { PublicNamed } from '../../../../../lib/log/public-api'
import styles from './item.module.css'
import { ItemLink } from '../../components/ItemLink'

type YearAfter = 'original' | 'english' | 'heading'

const Year = ({ year }: { year: string | undefined }) =>
  year === undefined ? null : <span className={styles.titleYear}> · {year}</span>

export const Named = ({ named }: { named: PublicNamed }) =>
  named.slug === undefined ? (
    <span>{named.title}</span>
  ) : (
    <ItemLink href={namedPath({ ...named, slug: named.slug })}>
      {named.title || named.slug}
    </ItemLink>
  )

export const NamedList = ({ names }: { names: PublicNamed[] }) => (
  <span>
    {names.map((named, i) => (
      <span key={`${named.title}-${i}`}>
        {i > 0 && ', '}
        <Named named={named} />
      </span>
    ))}
  </span>
)

const writtenBy = (fields: Record<string, unknown>, by: PublicNamed[]): PublicNamed[] =>
  by.length > 0 ? by : listField(fields, 'authors').map((title) => ({ kind: 'author', title }))

export const BookTitles = ({
  fields,
  by,
  translators
}: {
  fields: Record<string, unknown>
  by: PublicNamed[]
  translators: string[]
}) => {
  const lines = titleLinesOf(fields)
  const year = firstYearOf(fields)
  const yearAfter: YearAfter = lines.original ? 'original' : lines.english ? 'english' : 'heading'
  const authors = writtenBy(fields, by)
  return (
    <Stack>
      <h1>
        {lines.heading}
        {yearAfter === 'heading' && <Year year={year} />}
      </h1>
      {lines.english && (
        <p className={styles.titleLine}>
          {lines.english}
          {yearAfter === 'english' && <Year year={year} />}
        </p>
      )}
      {lines.original && (
        <p className={styles.titleLine}>
          {lines.original}
          <Year year={year} />
        </p>
      )}
      {(authors.length > 0 || translators.length > 0) && (
        <MetaLine>
          {authors.length > 0 && <NamedList names={authors} />}
          {translators.length > 0 && <MetaItem>translated by {translators.join(', ')}</MetaItem>}
        </MetaLine>
      )}
    </Stack>
  )
}
