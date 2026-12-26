'use client'

import { useSearchParams } from 'next/navigation'
import { useState, type CSSProperties } from 'react'
import { publicImageURL } from '../../../../lib/log/images'
import { itemPath } from '../../../../lib/log/present'
import type { GenreTree } from '../../../../lib/log/types'
import styles from './genres.module.css'
import { blocksIn, focusOf, isLabelled, pathTo, shareText, type Block } from './genres'
import { ItemLink } from '../components/ItemLink'

const GENRE_PARAM = 'genre'

type Picked = { within: string; key: string }

const hrefOpening = (genre: string | undefined) => {
  const params = new URLSearchParams(window.location.search)
  if (genre) params.set(GENRE_PARAM, genre)
  else params.delete(GENRE_PARAM)
  return `${window.location.pathname}?${params}`
}

const playsText = (plays: number) => plays.toLocaleString('en-US').replaceAll(',', ' ')

const grow = (plays: number) => ({ '--grow': plays }) as CSSProperties

const Inside = ({ block }: { block: Block }) =>
  block.kind === 'opens' && (
    <span className={styles.inside} aria-hidden>
      {block.inside.map((part, at) => (
        <span key={at} style={grow(part.plays)} />
      ))}
    </span>
  )

export const GenreBand = ({ kind, tree }: { kind: string; tree: GenreTree }) => {
  const path = pathTo(tree, useSearchParams().get(GENRE_PARAM))
  const within = path.join('›')
  const [pickedIn, setPickedIn] = useState<Picked>()
  const picked = pickedIn?.within === within ? pickedIn.key : undefined
  const blocks = blocksIn(tree, path)
  const focus = focusOf(tree, blocks, path, picked)

  const goTo = (to: string[]) => {
    if (to.length === path.length) return
    window.history.pushState(null, '', hrefOpening(to.at(-1)))
  }
  const choose = (block: Block) => {
    if (block.kind === 'opens') {
      goTo([...path, block.name])
      return
    }
    setPickedIn(picked === block.key ? undefined : { within, key: block.key })
  }

  const trail = [{ name: 'all genres', to: [] as string[] }].concat(
    path.map((name, at) => ({ name, to: path.slice(0, at + 1) }))
  )

  return (
    <div className={styles.genres}>
      <nav className={styles.path} aria-label="genre path">
        {trail.map((step, at) => (
          <span key={step.name} className={styles.step}>
            {at > 0 && (
              <span className={styles.separator} aria-hidden>
                ›
              </span>
            )}
            <button
              type="button"
              aria-current={at === trail.length - 1 ? 'location' : undefined}
              onClick={() => goTo(step.to)}
            >
              {step.name}
            </button>
          </span>
        ))}
      </nav>
      <div className={styles.band}>
        {blocks.map((block) => {
          const share = shareText(block.part.plays, tree.plays)
          const labelled = isLabelled(block.part, blocks)
          return (
            <button
              key={block.key}
              type="button"
              className={styles.block}
              data-kind={block.kind}
              style={grow(block.part.plays)}
              title={`${block.name} · ${share}`}
              aria-label={`${block.name}, ${share}`}
              aria-pressed={block.kind === 'opens' ? undefined : picked === block.key}
              onClick={() => choose(block)}
            >
              {labelled && <span className={styles.name}>{block.name}</span>}
              {labelled && <span className={styles.share}>{share}</span>}
              <Inside block={block} />
            </button>
          )
        })}
      </div>
      <section className={styles.focus} aria-live="polite">
        {focus ? (
          <>
            <div>
              <h2>{focus.name}</h2>
              <p className={styles.summary}>
                {shareText(focus.part.plays, tree.plays)} of plays · {focus.part.artists} artists
              </p>
            </div>
            <ol className={styles.artists}>
              {focus.part.top.map((id) => {
                const artist = tree.artists[id]
                return (
                  artist && (
                    <li key={id}>
                      <ItemLink
                        href={itemPath({ kind, slug: artist.slug })}
                        className={styles.artist}
                      >
                        <span className={styles.thumb}>
                          {artist.picture && (
                            <img src={publicImageURL(artist.picture)} alt="" loading="lazy" />
                          )}
                        </span>
                        {artist.title}
                      </ItemLink>
                    </li>
                  )
                )
              })}
            </ol>
          </>
        ) : (
          <p className={styles.summary}>
            {playsText(tree.plays)} plays by artists with a genre. Click a genre to open it.
          </p>
        )}
      </section>
    </div>
  )
}
