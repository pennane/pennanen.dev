'use client'

import Link from 'next/link'
import { useSearchParams } from 'next/navigation'
import { Suspense, type ReactNode } from 'react'
import { ItemLink } from '../../components/ItemLink'
import { usePresentation } from '../../components/PresentationContext'
import { useViewedItems, type ViewedItems } from '../everyItem'
import styles from './item.module.css'
import { neighboursInView, viewSearch, type Neighbouring, type Place } from './neighbours'

type ReadableParams = { get: (name: string) => string | null }

const NO_PARAMS = new URLSearchParams()

const withParams = (render: (params: ReadableParams) => ReactNode) => {
  const FromURL = () => render(useSearchParams())
  return (
    <Suspense fallback={render(NO_PARAMS)}>
      <FromURL />
    </Suspense>
  )
}

type KindLinkProps = { kind: string; title: string }

const KindLinkIn = ({ kind, title, params }: KindLinkProps & { params: ReadableParams }) => (
  <Link href={`/log/${kind}${viewSearch(usePresentation(), kind, params)}`}>{title}</Link>
)

export const KindLink = ({ kind, title }: KindLinkProps) =>
  withParams((params) => <KindLinkIn kind={kind} title={title} params={params} />)

const NEIGHBOURS_PLACES = { top: styles.neighboursTop, bottom: styles.neighboursBottom }

type Spot = keyof typeof NEIGHBOURS_PLACES

type NeighboursProps = { place: Place; spot: Spot }

type NeighbourLinksProps = Neighbouring & { spot: Spot; items: ViewedItems['state'] }

const NeighbourLinks = ({ previous, next, spot, items }: NeighbourLinksProps) => (
  <nav className={`${styles.neighbours} ${NEIGHBOURS_PLACES[spot]}`} data-items={items}>
    {previous && (
      <ItemLink href={previous.href} rel="prev" className={styles.previous}>
        ← {previous.title}
      </ItemLink>
    )}
    {next && (
      <ItemLink href={next.href} rel="next" className={styles.next}>
        {next.title} →
      </ItemLink>
    )}
  </nav>
)

const ViewedNeighbours = ({ place, spot, search }: NeighboursProps & { search: string }) => {
  const presentation = usePresentation()
  const viewed = useViewedItems(place.kind)
  const found =
    viewed.state === 'loaded' ? neighboursInView(presentation, viewed.items, place, search) : {}
  return <NeighbourLinks {...found} spot={spot} items={viewed.state} />
}

const NeighboursIn = ({ place, spot, params }: NeighboursProps & { params: ReadableParams }) => {
  const search = viewSearch(usePresentation(), place.kind, params)
  return search ? (
    <ViewedNeighbours place={place} spot={spot} search={search} />
  ) : (
    <NeighbourLinks {...place.byDefault} spot={spot} items="loaded" />
  )
}

export const Neighbours = ({ place, spot }: NeighboursProps) =>
  withParams((params) => <NeighboursIn place={place} spot={spot} params={params} />)
