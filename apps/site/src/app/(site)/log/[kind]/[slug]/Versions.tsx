import { Lede, MetaLine } from '../../../../../components/MetaLine'
import { Gap, Stack } from '../../../../../components/Stack'
import { WrapInBox } from '../../../../../components/WrapInBox'
import { storedImageURL } from '../../../../../lib/log/images'
import {
  itemPath,
  listField,
  pageFieldsOf,
  plainCoverOf,
  statusLabel,
  textField,
  type PageField
} from '../../../../../lib/log/present'
import type { PublicContent, PublicNamed, PublicVersion } from '../../../../../lib/log/public-api'
import type { Presentation } from '../../../../../lib/log/types'
import { ScoreParts } from '../../components/Scores'
import { NamedList } from './BookTitles'
import { PlainCover } from './PlainCover'
import { OutsideTakes, Visions } from './Writing'
import styles from './item.module.css'
import { ItemLink } from '../../components/ItemLink'

const BOOK = 'book'

export const FactList = ({ facts }: { facts: PageField[] }) =>
  facts.length === 0 ? null : (
    <dl className={styles.fields}>
      {facts.map(({ key, name, value }) => (
        <div key={key}>
          <dt>{name}</dt>
          <dd>{value}</dd>
        </div>
      ))}
    </dl>
  )

export const BookCover = ({
  fields,
  photo
}: {
  fields: Record<string, unknown>
  photo?: string
}) => {
  const cover = plainCoverOf({ kind: BOOK, fields })
  if (photo) return <img className={styles.picture} alt="" src={storedImageURL(photo)} />
  return cover ? <PlainCover cover={cover} place="page" /> : null
}

const Version = ({ version, facts }: { version: PublicVersion; facts: PageField[] }) => {
  const translators = listField(version.fields, 'translators')
  return (
    <section id={version.anchor} className={styles.version}>
      <Stack gap={Gap.large} alignItems="stretch">
        <header>
          <WrapInBox>
            <h3>{textField(version.fields, 'title') ?? version.anchor}</h3>
          </WrapInBox>
        </header>
        <div className={styles.heading} data-shape="tall">
          <BookCover fields={version.fields} photo={version.sleeve.front} />
          <Stack>
            <MetaLine>
              <span>{statusLabel(version.status)}</span>
              <ScoreParts kind={BOOK} scores={version.scores} />
            </MetaLine>
            {translators.length > 0 && (
              <MetaLine>
                <span>translated by {translators.join(', ')}</span>
              </MetaLine>
            )}
            {version.blurb && <Lede>{version.blurb}</Lede>}
            <FactList facts={facts} />
          </Stack>
        </div>
        <OutsideTakes takes={version.takes} />
        {version.prose.trim() && <Visions prose={version.prose} />}
      </Stack>
    </section>
  )
}

export const versionFactsOf = (
  version: PublicVersion,
  presentation: Presentation,
  shownElsewhere: string[]
) =>
  pageFieldsOf({ kind: BOOK, fields: version.fields, takes: version.takes }, presentation).filter(
    ({ key }) => !shownElsewhere.includes(key)
  )

export const Versions = ({
  versions,
  presentation,
  shownElsewhere
}: {
  versions: PublicVersion[]
  presentation: Presentation
  shownElsewhere: string[]
}) => (
  <>
    {versions.map((version) => (
      <Version
        key={version.anchor}
        version={version}
        facts={versionFactsOf(version, presentation, shownElsewhere)}
      />
    ))}
  </>
)

export const AlsoIn = ({ collections }: { collections: PublicNamed[] }) =>
  collections.length === 0 ? null : (
    <p className={styles.alsoIn}>
      also in: <NamedList names={collections} />
    </p>
  )

export const Contents = ({ contents }: { contents: PublicContent[] }) =>
  contents.length === 0 ? null : (
    <section>
      <Stack gap={Gap.large} alignItems="stretch">
        <header>
          <WrapInBox>
            <h3>contains</h3>
          </WrapInBox>
        </header>
        <ul className={styles.parts}>
          {contents.map((content, i) => (
            <li key={`${content.title}-${i}`}>
              {content.slug === undefined ? (
                <span>{content.title}</span>
              ) : (
                <ItemLink href={itemPath({ kind: BOOK, slug: content.slug })}>
                  {content.title}
                </ItemLink>
              )}
            </li>
          ))}
        </ul>
      </Stack>
    </section>
  )
