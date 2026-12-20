import { DiscIcon, Link2 } from 'lucide-react'
import type { Metadata } from 'next'
import Image from 'next/image'
import Link from 'next/link'
import { notFound } from 'next/navigation'
import { Lede, MetaItem, MetaLine, MetaLink } from '../../../../../components/MetaLine'
import { Gap, Stack } from '../../../../../components/Stack'
import { WrapInBox } from '../../../../../components/WrapInBox'
import {
  bannerOf,
  clockOf,
  isPublicKind,
  itemPath,
  kindTitle,
  pageFieldsOf,
  playHistoryLine,
  shownTake,
  statusLabel,
  statusUsedAs,
  textField,
  TIME_SPENT_LABELS,
  titleOf,
  toListed,
  trackListeningOf
} from '../../../../../lib/log/present'
import {
  logPublic,
  type PublicItem,
  type PublicParts,
  type PublicWorks
} from '../../../../../lib/log/public-api'
import { storedImageURL } from '../../../../../lib/log/images'
import type { Presentation } from '../../../../../lib/log/types'
import { baseUrl } from '../../../../sitemap'
import { formatDate } from '../../../lib'
import { ItemList } from '../../components/ItemRow'
import { Prose } from '../../components/Prose'
import { ScoreParts } from '../../components/Scores'
import { Tags } from '../../components/Tags'
import logStyles from '../../components/log.module.css'
import { EditionTabs } from './EditionTabs'
import { KindLink, Neighbours } from './InView'
import { Listening, type ListenedPart } from './Listening'
import styles from './item.module.css'
import { TurningSleeve } from './TurningSleeve'
import { mapTracklists, type EditionLabel, type Tracklists } from './tracklists'

type Params = Promise<{ kind: string; slug: string }>

const findItem = async (params: Params) => {
  const { kind, slug } = await params
  if (!isPublicKind(await logPublic.presentation(), kind)) return undefined
  return logPublic.item(kind, slug)
}

export async function generateStaticParams() {
  return []
}

const summaryOf = (item: PublicItem) => item.blurb || undefined

export async function generateMetadata({ params }: { params: Params }): Promise<Metadata> {
  const item = await findItem(params)
  if (!item) return {}
  const title = titleOf(item)
  const description = summaryOf(item)
  return {
    metadataBase: new URL(baseUrl),
    title: `${title} as ap saw it`,
    description,
    openGraph: {
      title,
      description,
      type: 'article',
      url: `${baseUrl}${itemPath(item)}`
    },
    twitter: { card: 'summary_large_image', title, description }
  }
}

const PICTURE_WIDTH = 460
const PICTURE_HEIGHT = 215

const Facts = ({ item, presentation }: { item: PublicItem; presentation: Presentation }) => {
  const link = textField(item.fields, 'link')
  return (
    <MetaLine>
      {statusUsedAs(presentation.kinds[item.kind], 'page') && (
        <span>{statusLabel(item.status)}</span>
      )}
      <ScoreParts kind={item.kind} scores={item.scores} />
      {item.timeSpent && <span>{TIME_SPENT_LABELS[item.timeSpent]}</span>}
      {link && <MetaLink href={link} icon={Link2} />}
    </MetaLine>
  )
}

type ShownSleeve =
  { shape: 'turning'; front: string; back: string } | { shape: 'still'; front: string }

const shownSleeveOf = ({ front, back }: PublicItem['sleeve']): ShownSleeve | undefined => {
  if (front && back)
    return { shape: 'turning', front: storedImageURL(front), back: storedImageURL(back) }
  if (front) return { shape: 'still', front: storedImageURL(front) }
  return undefined
}

const SLEEVE_SIZE = 800

const Sleeve = ({ sleeve }: { sleeve: ShownSleeve }) =>
  sleeve.shape === 'turning' ? (
    <TurningSleeve front={sleeve.front} back={sleeve.back} />
  ) : (
    <Image
      className={styles.picture}
      alt=""
      src={sleeve.front}
      width={SLEEVE_SIZE}
      height={SLEEVE_SIZE}
      unoptimized
      priority
    />
  )

type Pressing = PublicItem['pressings'][number]

const pressingNumber = (pressing: Pressing) =>
  [pressing.label, pressing.catalogueNumber].filter(Boolean).join(' ')

const Pressings = ({ pressings }: { pressings: Pressing[] }) => (
  <Stack gap={Gap.small} alignItems="stretch">
    {pressings.map((pressing, copy) => (
      <MetaLine key={copy}>
        <span>On vinyl</span>
        <span>{pressing.format}</span>
        {pressingNumber(pressing) && <span>{pressingNumber(pressing)}</span>}
        {pressing.pressingYear && <span>{pressing.pressingYear} pressing</span>}
        <MetaLink href={pressing.link} icon={DiscIcon}>
          Discogs
        </MetaLink>
        {pressing.inCollectionSince && (
          <span>In collection since {formatDate(pressing.inCollectionSince)}</span>
        )}
        {pressing.folder && <span>In “{pressing.folder}”</span>}
      </MetaLine>
    ))}
  </Stack>
)

type Edition = PublicItem['editions'][number]

const TRACKS_TITLE = 'tracks'

const labelOf = (edition: Edition, position: number): EditionLabel => ({
  position,
  title: edition.title,
  year: edition.year,
  tracks: edition.tracklist.length,
  link: edition.link,
  standing: edition.standing
})

const tracklistsOf = (item: PublicItem): Tracklists<Part> | undefined => {
  const title = item.parts?.title ?? TRACKS_TITLE
  const listed = item.editions.filter((edition) => edition.tracklist.length > 0)
  if (listed.length > 1)
    return {
      title,
      shape: 'editions',
      editions: listed.map((edition, position) => ({
        label: labelOf(edition, position),
        parts: edition.tracklist
      }))
    }
  if (listed.length === 1) return { title, shape: 'one', parts: listed[0].tracklist }
  if (item.parts) return { title, shape: 'one', parts: item.parts.items }
  return undefined
}

const PARAGRAPH_BREAK = /\n\s*\n/

const OutsideTakes = ({ item }: { item: PublicItem }) => {
  const takes = item.takes.map(shownTake).filter((take) => take.marks.length > 0 || take.text)
  if (takes.length === 0) return null
  return (
    <>
      {takes.map((take) => (
        <section key={take.source} className={styles.take}>
          <Stack gap={Gap.medium} alignItems="stretch">
            <header>
              <WrapInBox>
                <h3>{take.source}</h3>
              </WrapInBox>
            </header>
            {take.marks.length > 0 && <p className={styles.takeMarks}>{take.marks.join(' ')}</p>}
            {take.text?.split(PARAGRAPH_BREAK).map((paragraph, i) => (
              <p key={i}>{paragraph}</p>
            ))}
          </Stack>
        </section>
      ))}
    </>
  )
}

const lengthOf = (fields: Record<string, unknown>) => {
  const seconds = fields.duration
  return typeof seconds === 'number' ? clockOf(seconds) : undefined
}

type Part = PublicParts['items'][number]

const PartTitle = ({ part }: { part: Part }) => {
  const title = textField(part.fields, 'title')
  if (part.slug === undefined) return <span>{title}</span>
  return <Link href={itemPath({ kind: part.kind, slug: part.slug })}>{title}</Link>
}

const PartFacts = ({ part }: { part: Part }) => (
  <>
    <ScoreParts kind={part.kind} scores={part.scores} />
    {lengthOf(part.fields) && <span>{lengthOf(part.fields)}</span>}
  </>
)

const listenedParts = (parts: Part[]): ListenedPart[] =>
  parts.map((part, i) => ({
    key: String(i),
    title: <PartTitle part={part} />,
    facts: <PartFacts part={part} />,
    days: part.playHistory?.days ?? [],
    allTime: trackListeningOf(part.fields, part.playHistory),
    heard: part.playHistory ? 'played' : 'unplayed'
  }))

const listenedWorks = (works: PublicWorks, presentation: Presentation) => ({
  kind: works.kind,
  title: works.title,
  items: works.items.map((work) => ({
    listed: toListed(work, presentation),
    listing: work.listing,
    days: work.playHistory?.days ?? [],
    allTimePlays: work.playHistory?.plays ?? 0
  }))
})

const Tracklist = ({ parts }: { parts: Part[] }) => (
  <ol className={styles.parts}>
    {parts.map((part, i) => (
      <li key={i}>
        <PartTitle part={part} />
        <MetaLine>
          <PartFacts part={part} />
          {trackListeningOf(part.fields, part.playHistory) && (
            <span>{trackListeningOf(part.fields, part.playHistory)}</span>
          )}
        </MetaLine>
      </li>
    ))}
  </ol>
)

const Parts = ({ tracklists }: { tracklists: Tracklists<Part> }) => (
  <section>
    <Stack gap={Gap.large} alignItems="stretch">
      <header>
        <WrapInBox>
          <h3>{tracklists.title}</h3>
        </WrapInBox>
      </header>
      {tracklists.shape === 'one' ? (
        <Tracklist parts={tracklists.parts} />
      ) : (
        <EditionTabs editions={tracklists.editions.map(({ label }) => label)}>
          {tracklists.editions.map(({ label, parts }) => (
            <Tracklist key={label.position} parts={parts} />
          ))}
        </EditionTabs>
      )}
    </Stack>
  </section>
)

const Works = ({ works, presentation }: { works: PublicWorks; presentation: Presentation }) => {
  const listed = works.items.filter((work) => work.listing === 'listed')
  const more = works.shown - listed.length
  return (
    <section>
      <Stack gap={Gap.large} alignItems="stretch">
        <header>
          <WrapInBox>
            <h3>{works.title}</h3>
          </WrapInBox>
        </header>
        <ItemList items={listed.map((work) => toListed(work, presentation))} />
        {more > 0 && (
          <MetaLine>
            <span>
              and {more} more {works.title}
            </span>
          </MetaLine>
        )}
      </Stack>
    </section>
  )
}

const Visions = ({ prose }: { prose: string }) => (
  <section>
    <Stack gap={Gap.large} alignItems="stretch">
      <header>
        <WrapInBox>
          <h3>visions</h3>
        </WrapInBox>
      </header>
      <Prose markdown={prose} />
    </Stack>
  </section>
)

export default async function ItemPage({ params }: { params: Params }) {
  const item = await findItem(params)
  if (!item) notFound()
  const [listed, presentation] = await Promise.all([
    logPublic.items(item.kind),
    logPublic.presentation()
  ])
  const picture = bannerOf(presentation, item)
  const sleeve = shownSleeveOf(item.sleeve)
  const place = {
    kind: item.kind,
    slug: item.slug,
    items: listed.map((other) => toListed(other, presentation))
  }
  const extras = pageFieldsOf(item, presentation)
  const tracklists = tracklistsOf(item)

  return (
    <article>
      <header>
        <Stack gap={Gap.large} alignItems="stretch">
          <nav className={logStyles.crumbs}>
            <Link href="/log">log</Link>
            <span className={logStyles.divider} aria-hidden>
              /
            </span>
            <KindLink place={place} title={kindTitle(presentation, item.kind)} />
            <span className={logStyles.divider} aria-hidden>
              /
            </span>
          </nav>
          <Neighbours place={place} spot="top" />
          <div className={styles.heading} data-shape={sleeve ? 'square' : picture?.shape}>
            {sleeve && <Sleeve sleeve={sleeve} />}
            {!sleeve && picture && (
              <Image
                className={styles.picture}
                alt=""
                src={picture.url}
                width={PICTURE_WIDTH}
                height={PICTURE_HEIGHT}
                unoptimized
                priority
              />
            )}
            <Stack>
              <h1>{titleOf(item)}</h1>
              {(item.by.length > 0 || item.partOf) && (
                <MetaLine>
                  {item.by.length > 0 && (
                    <MetaItem>
                      by
                      <span>
                        {item.by.map((creator, i) => (
                          <span key={itemPath(creator)}>
                            {i > 0 && ', '}
                            <Link href={itemPath(creator)}>{creator.title || creator.slug}</Link>
                          </span>
                        ))}
                      </span>
                    </MetaItem>
                  )}
                  {item.partOf && (
                    <MetaItem>
                      from
                      <Link href={itemPath(item.partOf)}>
                        {item.partOf.title || item.partOf.slug}
                      </Link>
                    </MetaItem>
                  )}
                </MetaLine>
              )}
              {item.blurb && <Lede>{item.blurb}</Lede>}
              <Facts item={item} presentation={presentation} />
              {item.pressings.length > 0 && <Pressings pressings={item.pressings} />}
            </Stack>
          </div>
        </Stack>
      </header>
      <Tags tags={item.tags} />
      {extras.length > 0 && (
        <dl className={styles.fields}>
          {extras.map(({ key, name, value }) => (
            <div key={key}>
              <dt>{name}</dt>
              <dd>{value}</dd>
            </div>
          ))}
        </dl>
      )}
      {item.playHistory ? (
        <Listening
          history={item.playHistory}
          allTime={playHistoryLine(item.playHistory, item.fields, presentation.kinds[item.kind])}
          parts={tracklists && mapTracklists(tracklists, listenedParts)}
          works={item.works.map((works) => listenedWorks(works, presentation))}
        />
      ) : (
        <>
          {tracklists && <Parts tracklists={tracklists} />}
          {item.works.map((works) => (
            <Works key={works.kind} works={works} presentation={presentation} />
          ))}
        </>
      )}
      <OutsideTakes item={item} />
      {item.prose.trim() && <Visions prose={item.prose} />}
      <Neighbours place={place} spot="bottom" />
    </article>
  )
}
