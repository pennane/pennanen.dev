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
  hasListPage,
  isPublicKind,
  itemPath,
  kindTitle,
  pageFieldsOf,
  playHistoryLine,
  statusLabel,
  statusUsedAs,
  textField,
  TIME_SPENT_LABELS,
  titleOf,
  toListed,
  trackListeningOf,
  formatPartialDate,
  listField,
  TITLE_LINE_FIELDS,
  titleLinesOf
} from '../../../../../lib/log/present'
import {
  logPublic,
  type PublicItem,
  type PublicPage,
  type PublicParts,
  type PublicWorks
} from '../../../../../lib/log/public-api'
import { storedImageURL } from '../../../../../lib/log/images'
import type { Presentation } from '../../../../../lib/log/types'
import { baseUrl } from '../../../../sitemap'
import { ItemList } from '../../components/ItemRow'
import { ScoreParts } from '../../components/Scores'
import { Tags } from '../../components/Tags'
import logStyles from '../../components/log.module.css'
import { EditionTabs } from './EditionTabs'
import { KindLink, Neighbours } from './InView'
import { Listening, type ListenedPart } from './Listening'
import styles from './item.module.css'
import { TurningSleeve } from './TurningSleeve'
import { BookTitles, NamedList } from './BookTitles'
import { AlsoIn, BookCover, Contents, FactList, Versions } from './Versions'
import { OutsideTakes, Visions } from './Writing'
import { listingStart } from '../listing'
import { placeOf } from './neighbours'
import { mapTracklists, type EditionLabel, type Tracklists } from './tracklists'
import { ItemLink } from '../../components/ItemLink'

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

const Sleeve = ({ sleeve }: { sleeve: ShownSleeve }) =>
  sleeve.shape === 'turning' ? (
    <TurningSleeve front={sleeve.front} back={sleeve.back} />
  ) : (
    <img className={styles.picture} alt="" src={sleeve.front} />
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
          <span>In collection since {formatPartialDate(pressing.inCollectionSince)}</span>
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

const lengthOf = (fields: Record<string, unknown>) => {
  const seconds = fields.duration
  return typeof seconds === 'number' ? clockOf(seconds) : undefined
}

type Part = PublicParts['items'][number]

const PartTitle = ({ part }: { part: Part }) => {
  const title = textField(part.fields, 'title')
  if (part.slug === undefined) return <span>{title}</span>
  return <ItemLink href={itemPath({ kind: part.kind, slug: part.slug })}>{title}</ItemLink>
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
  const more = works.shown - works.items.length
  return (
    <section>
      <Stack gap={Gap.large} alignItems="stretch">
        <header>
          <WrapInBox>
            <h3>{works.title}</h3>
          </WrapInBox>
        </header>
        <ItemList items={works.items.map((work) => toListed(work, presentation))} />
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

const BOOK = 'book'

const ORIGINAL_TITLE_FIELD = 'original_title'

const SHOWN_IN_THE_TITLES = [...TITLE_LINE_FIELDS, 'authors', 'translators']

type PageShape = 'thing' | 'one-version' | 'versions'

const pageShapeOf = (item: PublicPage): PageShape => {
  if (item.kind !== BOOK) return 'thing'
  return item.versions.length > 1 ? 'versions' : 'one-version'
}

const ByLine = ({ item }: { item: PublicPage }) =>
  item.by.length > 0 || item.partOf ? (
    <MetaLine>
      {item.by.length > 0 && (
        <MetaItem>
          by
          <NamedList names={item.by} />
        </MetaItem>
      )}
      {item.partOf && (
        <MetaItem>
          from
          <ItemLink href={itemPath(item.partOf)}>{item.partOf.title || item.partOf.slug}</ItemLink>
        </MetaItem>
      )}
    </MetaLine>
  ) : null

const Titles = ({ item, shape }: { item: PublicPage; shape: PageShape }) => {
  if (shape === 'thing') {
    const lines = titleLinesOf({ ...item.fields, title: titleOf(item) })
    return (
      <>
        <h1>{titleOf(item)}</h1>
        {lines.original && <p className={styles.titleLine}>{lines.original}</p>}
        <ByLine item={item} />
      </>
    )
  }
  return (
    <BookTitles
      fields={item.fields}
      by={item.by}
      translators={shape === 'one-version' ? listField(item.fields, 'translators') : []}
    />
  )
}

const factsOf = (item: PublicPage, shape: PageShape, presentation: Presentation) => {
  const facts = pageFieldsOf(item, presentation)
  if (shape === 'thing') return facts.filter(({ key }) => key !== ORIGINAL_TITLE_FIELD)
  if (shape === 'versions') return []
  return facts.filter(({ key }) => !SHOWN_IN_THE_TITLES.includes(key))
}

const photoIsTheirPicture = (presentation: Presentation, kind: string) =>
  (presentation.pictures[kind] ?? []).length === 0

const placeInList = async (presentation: Presentation, { kind, slug }: PublicPage) =>
  hasListPage(presentation, kind)
    ? placeOf(presentation, await listingStart(presentation, kind), { kind, slug })
    : undefined

export default async function ItemPage({ params }: { params: Params }) {
  const item = await findItem(params)
  if (!item) notFound()
  const presentation = await logPublic.presentation()
  const shape = pageShapeOf(item)
  const picture = bannerOf(presentation, item)
  const sleeve = photoIsTheirPicture(presentation, item.kind)
    ? undefined
    : shownSleeveOf(item.sleeve)
  const place = await placeInList(presentation, item)
  const extras = factsOf(item, shape, presentation)
  const tracklists = tracklistsOf(item)
  const ownWriting = shape !== 'versions'

  return (
    <article>
      <header>
        <Stack gap={Gap.large} alignItems="stretch">
          <nav className={logStyles.crumbs}>
            <Link href="/log">log</Link>
            <span className={logStyles.divider} aria-hidden>
              /
            </span>
            {place ? (
              <KindLink kind={item.kind} title={kindTitle(presentation, item.kind)} />
            ) : (
              <span>{kindTitle(presentation, item.kind)}</span>
            )}
            <span className={logStyles.divider} aria-hidden>
              /
            </span>
          </nav>
          {place && <Neighbours place={place} spot="top" />}
          <div
            className={styles.heading}
            data-shape={shape === 'thing' ? (sleeve ? 'square' : picture?.shape) : 'tall'}
          >
            {shape !== 'thing' && <BookCover fields={item.fields} photo={item.sleeve.front} />}
            {shape === 'thing' && sleeve && <Sleeve sleeve={sleeve} />}
            {shape === 'thing' && !sleeve && picture && (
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
              <Titles item={item} shape={shape} />
              {ownWriting && item.blurb && <Lede>{item.blurb}</Lede>}
              {ownWriting && <Facts item={item} presentation={presentation} />}
              {item.pressings.length > 0 && <Pressings pressings={item.pressings} />}
              <AlsoIn collections={item.alsoIn} />
            </Stack>
          </div>
        </Stack>
      </header>
      <Tags tags={item.tags} />
      <FactList facts={extras} />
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
      {shape === 'versions' && (
        <Versions
          versions={item.versions}
          presentation={presentation}
          shownElsewhere={SHOWN_IN_THE_TITLES}
        />
      )}
      <Contents contents={item.contents} />
      {ownWriting && <OutsideTakes takes={item.takes} />}
      {ownWriting && item.prose.trim() && <Visions prose={item.prose} />}
      {place && <Neighbours place={place} spot="bottom" />}
    </article>
  )
}
