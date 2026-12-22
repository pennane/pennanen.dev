'use client'

import { useState } from 'react'
import type { Saved } from '../actions'
import styles from './books.module.css'

export type Outcome =
  | { state: 'open' }
  | { state: 'saving' }
  | { state: 'refused'; error: string; problems: string[] }
  | { state: 'done'; said: string; problems: string[] }

export const NOTHING_TO_SAY: string[] = []

export const useOutcome = () => {
  const [outcome, setOutcome] = useState<Outcome>({ state: 'open' })
  const run = async <T,>(
    said: string | ((saved: T) => string),
    save: () => Promise<Saved<T>>,
    problemsOf: (saved: T) => string[]
  ): Promise<T | undefined> => {
    setOutcome({ state: 'saving' })
    try {
      const answered = await save()
      if ('refused' in answered) {
        setOutcome({ state: 'refused', error: answered.refused, problems: answered.problems })
        return undefined
      }
      setOutcome({
        state: 'done',
        said: typeof said === 'string' ? said : said(answered.saved),
        problems: problemsOf(answered.saved)
      })
      return answered.saved
    } catch (error) {
      setOutcome({ state: 'refused', error: String(error), problems: [] })
    }
    return undefined
  }
  return { outcome, run }
}

export const isBusy = (outcome: Outcome) => outcome.state === 'saving'

export const Lines = ({ lines }: { lines: string[] }) =>
  lines.length > 0 && (
    <ul className={styles.problems}>
      {lines.map((line) => (
        <li key={line}>{line}</li>
      ))}
    </ul>
  )

export const OutcomeNote = ({ outcome }: { outcome: Outcome }) => {
  switch (outcome.state) {
    case 'open':
      return null
    case 'saving':
      return <p className={styles.note}>saving…</p>
    case 'refused':
      return (
        <>
          <p className={styles.refused}>{outcome.error}</p>
          <Lines lines={outcome.problems} />
        </>
      )
    case 'done':
      return (
        <>
          <p className={styles.note}>{outcome.said}</p>
          <Lines lines={outcome.problems} />
        </>
      )
  }
}
