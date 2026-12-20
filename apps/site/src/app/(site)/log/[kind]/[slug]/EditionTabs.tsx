'use client'

import { useState, type ReactNode } from 'react'
import { MetaLine } from '../../../../../components/MetaLine'
import { Gap, Stack } from '../../../../../components/Stack'
import styles from './item.module.css'
import type { EditionLabel } from './tracklists'

const tracksPhrase = (tracks: number) => `${tracks} ${tracks === 1 ? 'track' : 'tracks'}`

const defaultOf = (editions: EditionLabel[]) =>
  (editions.find((edition) => edition.standing === 'default') ?? editions[0])?.position

export const EditionTabs = ({
  editions,
  children
}: {
  editions: EditionLabel[]
  children: ReactNode[]
}) => {
  const [picked, setPicked] = useState(() => defaultOf(editions))
  const chosen = editions.some((edition) => edition.position === picked)
    ? picked
    : defaultOf(editions)
  return (
    <Stack gap={Gap.large} alignItems="stretch">
      <div className={styles.editionTabs}>
        {editions.map((edition) => (
          <button
            key={edition.position}
            type="button"
            aria-pressed={edition.position === chosen}
            onClick={() => setPicked(edition.position)}
          >
            {edition.title}
            <span>{tracksPhrase(edition.tracks)}</span>
          </button>
        ))}
      </div>
      {editions.map((edition, i) => (
        <div key={edition.position} hidden={edition.position !== chosen}>
          <Stack gap={Gap.medium} alignItems="stretch">
            {(edition.year || edition.link) && (
              <MetaLine>
                {edition.year && <span>{edition.year}</span>}
                {edition.link && (
                  <span>
                    <a href={edition.link} rel="noreferrer" target="_blank">
                      Spotify ↗
                    </a>
                  </span>
                )}
              </MetaLine>
            )}
            {children[i]}
          </Stack>
        </div>
      ))}
    </Stack>
  )
}
