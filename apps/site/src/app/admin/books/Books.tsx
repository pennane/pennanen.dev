'use client'

import Link from 'next/link'
import { useState } from 'react'
import { DISMISSED, statusLabel } from '../../../lib/log/present'
import type {
  BookSaid,
  HeldCandidate,
  HeldDecision,
  HeldReason,
  HeldRow,
  Shelf,
  UncheckedTitles,
  UnclearAuthors
} from '../../../lib/log/types'
import { acceptTitles, answerHeldBook, nameMainAuthor } from '../actions'
import styles from './books.module.css'
import { NOTHING_TO_SAY, OutcomeNote, useOutcome, type Outcome } from './outcome'

const isSettled = (outcome: Outcome) => outcome.state === 'done' || outcome.state === 'saving'

const HELD_REASONS: Record<HeldReason, string> = {
  'probable-swap':
    'probably an edition swapped on the book site: a new row, and a missing one by the same author added the same day',
  'fits-several': 'this row fits several books in the log'
}

const SHELVES: Record<Shelf, string> = {
  none: 'no shelf',
  want: 'want',
  reading: 'reading',
  read: 'read',
  dropped: 'dropped'
}

const Said = ({ said, standing }: { said: BookSaid; standing: string }) => (
  <div className={styles.side}>
    <span className={styles.title}>{said.title}</span>
    <span className={styles.note}>{said.authors.join(', ') || 'no author'}</span>
    <span className={styles.note}>
      {[said.format, said.isbn ? `isbn ${said.isbn}` : 'no isbn'].filter(Boolean).join(' · ')}
    </span>
    <span className={styles.note}>{standing}</span>
  </div>
)

const candidateStanding = (candidate: HeldCandidate) =>
  [
    `in your log as ${statusLabel(candidate.status)}`,
    candidate.dismissal === DISMISSED && 'dismissed',
    !candidate.row && 'added by hand'
  ]
    .filter(Boolean)
    .join(' · ')

const HeldBook = ({ held }: { held: HeldRow }) => {
  const { outcome, run } = useOutcome()
  const answer = (said: string, decision: HeldDecision) =>
    run(
      said,
      () => answerHeldBook(held.id, decision),
      (answered) => answered.problems
    )
  const newRow: BookSaid = {
    title: held.title,
    authors: held.authors,
    isbn: held.isbn,
    format: held.format
  }
  return (
    <li className={styles.item}>
      <p className={styles.note}>{HELD_REASONS[held.reason]}</p>
      {held.candidates.map((candidate) => (
        <div key={candidate.itemId} className={styles.pair}>
          <div className={styles.sides}>
            <Said said={candidate.row ?? candidate.shown} standing={candidateStanding(candidate)} />
            <Said said={newRow} standing={`new on the book site, ${SHELVES[held.shelf]}`} />
          </div>
          {held.candidates.length > 1 && (
            <Link href={`/admin/entries/${candidate.itemId}`} className={styles.quiet}>
              open {candidate.title}
            </Link>
          )}
          <button
            type="button"
            className={styles.choice}
            disabled={isSettled(outcome)}
            onClick={() =>
              answer(`${held.title} is now ${candidate.title}’s edition`, {
                decision: 'same-entry',
                itemId: candidate.itemId
              })
            }
          >
            same entry as {candidate.title}
          </button>
        </div>
      ))}
      {held.candidates.length === 0 && (
        <div className={styles.sides}>
          <Said said={newRow} standing={`new on the book site, ${SHELVES[held.shelf]}`} />
        </div>
      )}
      <button
        type="button"
        className={styles.choice}
        disabled={isSettled(outcome)}
        onClick={() =>
          answer(`${held.title} is logged as another version`, { decision: 'another-version' })
        }
      >
        another version
      </button>
      <OutcomeNote outcome={outcome} />
    </li>
  )
}

const UnclearBook = ({ book }: { book: UnclearAuthors }) => {
  const { outcome, run } = useOutcome()
  const [typed, setTyped] = useState('')
  const name = (main: string) =>
    run(
      `${main} wrote ${book.title}`,
      () => nameMainAuthor(book.itemId, main),
      () => NOTHING_TO_SAY
    )
  return (
    <li className={styles.item}>
      <Link href={`/admin/entries/${book.itemId}`} className={styles.title}>
        {book.title}
      </Link>
      <p className={styles.note}>
        {book.names.length === 0
          ? 'the book site names nobody. who wrote it?'
          : 'the book site names several people. who wrote it?'}
      </p>
      <div className={styles.choices}>
        {book.names.map((candidate) => (
          <button
            key={candidate}
            type="button"
            className={styles.choice}
            disabled={isSettled(outcome)}
            onClick={() => name(candidate)}
          >
            {candidate}
          </button>
        ))}
        <form
          className={styles.typed}
          onSubmit={(event) => {
            event.preventDefault()
            if (typed.trim()) name(typed.trim())
          }}
        >
          <input
            className={styles.input}
            value={typed}
            placeholder="someone else"
            disabled={isSettled(outcome)}
            onChange={(event) => setTyped(event.target.value)}
          />
          <button
            type="submit"
            className={styles.quiet}
            disabled={isSettled(outcome) || !typed.trim()}
          >
            name
          </button>
        </form>
      </div>
      <OutcomeNote outcome={outcome} />
    </li>
  )
}

const UncheckedBook = ({ work }: { work: UncheckedTitles }) => {
  const { outcome, run } = useOutcome()
  return (
    <li className={styles.item}>
      <span className={styles.title}>{work.title}</span>
      <span className={styles.note}>{work.authors.join(', ')}</span>
      <dl className={styles.titles}>
        <dt>english title</dt>
        <dd>{work.englishTitle ?? 'not known'}</dd>
        <dt>original title</dt>
        <dd>{work.originalTitle ?? 'not known'}</dd>
        <dt>first year</dt>
        <dd>{work.firstYear ?? 'not known'}</dd>
      </dl>
      <div className={styles.choices}>
        <button
          type="button"
          className={styles.choice}
          disabled={isSettled(outcome)}
          onClick={() =>
            run(
              `${work.title}: titles accepted`,
              () => acceptTitles(work.workId),
              () => NOTHING_TO_SAY
            )
          }
        >
          right
        </button>
        <Link href={`/admin/entries/${work.itemId}`} className={styles.quiet}>
          correct them in the editor
        </Link>
      </div>
      <OutcomeNote outcome={outcome} />
    </li>
  )
}

const List = ({
  label,
  hint,
  count,
  children
}: {
  label: string
  hint: string
  count: number
  children: React.ReactNode
}) => (
  <section className={styles.list}>
    <h2 className={styles.label}>
      {label} <span className={styles.note}>{count}</span>
    </h2>
    <p className={styles.note}>{count === 0 ? 'nothing here' : hint}</p>
    <ul className={styles.items}>{children}</ul>
  </section>
)

export const Books = ({
  held,
  unclear,
  unchecked
}: {
  held: HeldRow[]
  unclear: UnclearAuthors[]
  unchecked: UncheckedTitles[]
}) => (
  <>
    <List
      label="held back"
      hint="rows the import did not log until you say what they are"
      count={held.length}
    >
      {held.map((row) => (
        <HeldBook key={row.id} held={row} />
      ))}
    </List>
    <List
      label="unclear authors"
      hint="no author is logged for these until you name one"
      count={unclear.length}
    >
      {unclear.map((book) => (
        <UnclearBook key={book.itemId} book={book} />
      ))}
    </List>
    <List
      label="titles to check"
      hint="found by finna, wikidata or open library; shared by every version of the work"
      count={unchecked.length}
    >
      {unchecked.map((work) => (
        <UncheckedBook key={work.workId} work={work} />
      ))}
    </List>
  </>
)
