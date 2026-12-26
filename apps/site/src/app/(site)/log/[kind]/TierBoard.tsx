'use client'

import { useState } from 'react'
import { itemPath, type ListedItem } from '../../../../lib/log/present'
import type { Axis } from '../../../../lib/log/types'
import { PlainCover } from './[slug]/PlainCover'
import { tierColour } from './tierColours'
import styles from './tiers.module.css'
import { tiersOf } from './view'
import { ItemLink } from '../components/ItemLink'

const WITHOUT_HOVER = '(hover: none)'

type Caption = 'shown' | 'hidden'

const TileFace = ({ item }: { item: ListedItem }) => {
  if (item.tile) return <img src={item.tile.url} alt="" loading="lazy" />
  if (item.cover) return <PlainCover cover={item.cover} place="tile" />
  return <span className={styles.titleTile}>{item.title}</span>
}

const Tile = ({
  item,
  search,
  caption,
  onReveal
}: {
  item: ListedItem
  search: string
  caption: Caption
  onReveal: () => void
}) => {
  const picture = item.tile
  return (
    <ItemLink
      href={itemPath(item) + search}
      className={styles.tile}
      data-shape={picture?.shape ?? (item.cover && 'tall')}
      data-caption={caption}
      aria-label={item.title}
      onClick={(event) => {
        if (caption === 'shown' || !window.matchMedia(WITHOUT_HOVER).matches) return
        event.preventDefault()
        onReveal()
      }}
    >
      <TileFace item={item} />
      <span className={styles.caption}>{item.title}</span>
    </ItemLink>
  )
}

export const TierBoard = ({
  items,
  axis,
  search
}: {
  items: ListedItem[]
  axis: Axis
  search: string
}) => {
  const [revealed, setRevealed] = useState<string>()
  const tiers = tiersOf(items, axis)
    .map((tier, i) => ({ ...tier, colour: tierColour(i) }))
    .filter((tier) => tier.items.length > 0)

  if (tiers.length === 0)
    return <p className={styles.nothing}>Nothing scored on {axis.name} yet.</p>

  return (
    <div className={styles.board}>
      {tiers.map(({ division, colour, items }) => (
        <section key={division.key} className={styles.tier} aria-label={division.name}>
          <div className={styles.label} style={{ background: colour }}>
            {division.name}
          </div>
          <div className={styles.tiles}>
            {items.map((item) => (
              <Tile
                key={item.slug}
                item={item}
                search={search}
                caption={revealed === item.slug ? 'shown' : 'hidden'}
                onReveal={() => setRevealed(item.slug)}
              />
            ))}
          </div>
        </section>
      ))}
    </div>
  )
}
