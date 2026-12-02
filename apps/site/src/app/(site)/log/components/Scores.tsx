'use client'

import { shownScores } from '../../../../lib/log/present'
import type { Presentation } from '../../../../lib/log/types'
import styles from './log.module.css'
import { usePresentation } from './PresentationContext'

export const ScoreParts = ({ kind, scores }: { kind: string; scores: Record<string, string> }) => {
  const shown = shownScores(usePresentation(), kind, scores)
  return (
    <>
      {shown.map(({ axis, axisName, division }) => (
        <span key={axis} className={styles.score}>
          <span className={styles.axis}>{axisName}</span>
          <span className={styles.word}>{division}</span>
        </span>
      ))}
    </>
  )
}

const rowScoresOf = (presentation: Presentation, kind: string, scores: Record<string, string>) => {
  const hidden = presentation.kinds[kind]?.axesWithoutRows ?? []
  return Object.fromEntries(Object.entries(scores).filter(([axis]) => !hidden.includes(axis)))
}

export const Scores = ({ kind, scores }: { kind: string; scores: Record<string, string> }) => {
  const shown = rowScoresOf(usePresentation(), kind, scores)
  return Object.keys(shown).length === 0 ? null : (
    <span className={styles.scores}>
      <ScoreParts kind={kind} scores={shown} />
    </span>
  )
}
