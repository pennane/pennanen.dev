'use client'

import { useState } from 'react'
import type { BookFound, BookSource } from '../../../lib/log/types'
import { searchBooks } from '../actions'
import { CatalogueSearch } from './CatalogueSearch'
import styles from './queue.module.css'

const FROM_OPEN_LIBRARY = 'open-library:'

const catalogueNameOf = (ref: string) =>
  ref.startsWith(FROM_OPEN_LIBRARY) ? 'open library' : 'finna'

const shownBook = (result: BookFound) => ({
  key: result.ref,
  name: result.title,
  detail: [
    result.authors.join(', '),
    result.year,
    result.publisher,
    result.translators.length > 0 && `translated by ${result.translators.join(', ')}`,
    result.isbn,
    catalogueNameOf(result.ref)
  ]
    .filter(Boolean)
    .join(' · '),
  itemId: result.itemId
})

const needsATypedAuthor = (result: BookFound) =>
  result.authors.length === 0 ||
  (result.ref.startsWith(FROM_OPEN_LIBRARY) && result.authors.length > 1)

export const BookSearch = (props: {
  initialQuery?: string
  autoFocus?: boolean
  onPick: (result: BookFound) => void
  nothingFits?: (query: string) => React.ReactNode
}) => (
  <CatalogueSearch
    catalogue="finna and open library"
    search={searchBooks}
    shown={shownBook}
    {...props}
  />
)

export type BookChoice = { title: string; source: BookSource } | { title: string; itemId: number }

type Picking =
  | { state: 'searching' }
  | { state: 'typing'; title: string }
  | { state: 'naming'; result: BookFound }

const isNamed = (text: string) => text.trim() !== ''

const TitleAndAuthor = ({
  initialTitle,
  onAdd,
  onBack
}: {
  initialTitle: string
  onAdd: (title: string, author: string) => void
  onBack: () => void
}) => {
  const [title, setTitle] = useState(initialTitle)
  const [author, setAuthor] = useState('')
  const ready = isNamed(title) && isNamed(author)
  return (
    <form
      className={styles.choices}
      onSubmit={(event) => {
        event.preventDefault()
        if (ready) onAdd(title.trim(), author.trim())
      }}
    >
      <input
        className={styles.choice}
        value={title}
        placeholder="title"
        onChange={(event) => setTitle(event.target.value)}
      />
      <input
        className={styles.choice}
        value={author}
        autoFocus
        placeholder="author"
        onChange={(event) => setAuthor(event.target.value)}
      />
      <button type="submit" className={styles.choice} disabled={!ready}>
        add
      </button>
      <button type="button" className={styles.quiet} onClick={onBack}>
        back to search
      </button>
    </form>
  )
}

const AuthorOfARecord = ({
  result,
  onAdd,
  onBack
}: {
  result: BookFound
  onAdd: (author: string) => void
  onBack: () => void
}) => {
  const [author, setAuthor] = useState('')
  return (
    <form
      className={styles.choices}
      onSubmit={(event) => {
        event.preventDefault()
        if (isNamed(author)) onAdd(author.trim())
      }}
    >
      <p className={styles.prompt}>
        {result.authors.length === 0
          ? `${result.title} names no writer. who wrote it?`
          : `${result.title} lists ${result.authors.join(', ')}. who wrote it?`}
      </p>
      <input
        className={styles.choice}
        value={author}
        autoFocus
        placeholder="author"
        onChange={(event) => setAuthor(event.target.value)}
      />
      <button type="submit" className={styles.choice} disabled={!isNamed(author)}>
        add
      </button>
      <button type="button" className={styles.quiet} onClick={onBack}>
        back to search
      </button>
    </form>
  )
}

export const BookPicker = ({
  autoFocus,
  onChoose
}: {
  autoFocus?: boolean
  onChoose: (choice: BookChoice) => void
}) => {
  const [picking, setPicking] = useState<Picking>({ state: 'searching' })
  const back = () => setPicking({ state: 'searching' })

  const pick = (result: BookFound) => {
    if (result.itemId !== undefined) onChoose({ title: result.title, itemId: result.itemId })
    else if (needsATypedAuthor(result)) setPicking({ state: 'naming', result })
    else onChoose({ title: result.title, source: { ref: result.ref } })
  }

  switch (picking.state) {
    case 'searching':
      return (
        <BookSearch
          autoFocus={autoFocus}
          onPick={pick}
          nothingFits={(query) => (
            <button
              type="button"
              className={styles.quiet}
              onClick={() => setPicking({ state: 'typing', title: query })}
            >
              not here? type in “{query}” with its author
            </button>
          )}
        />
      )
    case 'typing':
      return (
        <TitleAndAuthor
          initialTitle={picking.title}
          onBack={back}
          onAdd={(title, author) =>
            onChoose({ title, source: { typed: { title, author, with: [] } } })
          }
        />
      )
    case 'naming':
      return (
        <AuthorOfARecord
          result={picking.result}
          onBack={back}
          onAdd={(author) =>
            onChoose({
              title: picking.result.title,
              source: { ref: picking.result.ref, author }
            })
          }
        />
      )
  }
}
