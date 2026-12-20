'use client'

import { useId, useState, type ReactNode } from 'react'
import { MetaLine } from '../../../../../components/MetaLine'
import { Gap, Stack } from '../../../../../components/Stack'
import styles from './item.module.css'
import type { EditionLabel } from './tracklists'

const tracksPhrase = (tracks: number) => `${tracks} ${tracks === 1 ? 'track' : 'tracks'}`

export const EditionTabs = ({
  editions,
  children
}: {
  editions: EditionLabel[]
  children: ReactNode[]
}) => {
  const [chosen, setChosen] = useState(0)
  const id = useId()
  const tabId = (i: number) => `${id}-tab-${i}`
  const panelId = (i: number) => `${id}-panel-${i}`
  return (
    <Stack gap={Gap.large} alignItems="stretch">
      <div role="tablist" aria-label="editions" className={styles.editionTabs}>
        {editions.map((edition, i) => (
          <button
            key={edition.link}
            type="button"
            role="tab"
            id={tabId(i)}
            aria-controls={panelId(i)}
            aria-selected={i === chosen}
            onClick={() => setChosen(i)}
          >
            {edition.title}
            <span>{tracksPhrase(edition.tracks)}</span>
          </button>
        ))}
      </div>
      {editions.map((edition, i) => (
        <div
          key={edition.link}
          role="tabpanel"
          id={panelId(i)}
          aria-labelledby={tabId(i)}
          hidden={i !== chosen}
        >
          <Stack gap={Gap.medium} alignItems="stretch">
            <MetaLine>
              {edition.year && <span>{edition.year}</span>}
              <span>
                <a href={edition.link} rel="noreferrer" target="_blank">
                  Spotify ↗
                </a>
              </span>
            </MetaLine>
            {children[i]}
          </Stack>
        </div>
      ))}
    </Stack>
  )
}
