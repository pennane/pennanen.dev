'use client'

import Link from 'next/link'
import { useState } from 'react'
import type {
  BookEdition,
  BookNamed,
  BookFormat,
  ContentChoice,
  EditionOrigin,
  EditionPage,
  SharedTitleField,
  SharedTitles,
  TypedEdition
} from '../../../lib/log/types'
import { BOOK_FORMATS } from '../../../lib/log/types'
import { BookPicker, BookSearch, type BookChoice } from '../_queue/BookSearch'
import { versionStandingOf } from '../_queue/placing'
import {
  addBookVersion,
  changeSharedTitles,
  chooseBookEdition,
  clearReadIn,
  decideBookWork,
  findBooks,
  joinThisWork,
  makeMainVersion,
  setBookContents,
  setReadIn
} from '../actions'
import { isBusy, NOTHING_TO_SAY, OutcomeNote, useOutcome } from '../books/outcome'
import type { BookSubject } from './Editor'
import { isPlainClick } from './plainClick'
import styles from './editor.module.css'

const ORIGINS: Record<EditionOrigin, string> = {
  finna: 'chosen from finna',
  'open-library': 'chosen from open library',
  typed: 'typed in by you',
  confirmed: 'confirmed by you',
  'book-site': 'changed on the book site after the first import'
}

const standingInWords = (page: EditionPage) =>
  page.standing === 'guessed'
    ? 'guessed from the book site’s row: publisher, year, pages and translators stay off the public page until you choose an edition'
    : `chosen, ${ORIGINS[page.edition.chosenOn]}: every detail shows`

const editionLines = (edition: BookEdition) =>
  [
    edition.title,
    edition.translators?.length && `translated by ${edition.translators.join(', ')}`,
    [edition.publisher, edition.year].filter(Boolean).join(' '),
    edition.pages && `${edition.pages} pages`,
    [edition.format, edition.language].filter(Boolean).join(', '),
    edition.isbn ? `isbn ${edition.isbn}` : 'no isbn'
  ].filter((line): line is string => typeof line === 'string' && line !== '')

const Section = ({ label, children }: { label: string; children: React.ReactNode }) => (
  <section className={styles.section}>
    <h2 className={styles.label}>{label}</h2>
    {children}
  </section>
)

const listOf = (text: string) =>
  text
    .split(',')
    .map((part) => part.trim())
    .filter(Boolean)

const TypedEditionForm = ({
  initial,
  disabled,
  onChoose
}: {
  initial: BookEdition
  disabled: boolean
  onChoose: (typed: TypedEdition) => void
}) => {
  const [title, setTitle] = useState(initial.title)
  const [translators, setTranslators] = useState(initial.translators?.join(', ') ?? '')
  const [publisher, setPublisher] = useState(initial.publisher ?? '')
  const [year, setYear] = useState(initial.year ?? '')
  const [pages, setPages] = useState(initial.pages ? String(initial.pages) : '')
  const [isbn, setIsbn] = useState(initial.isbn ?? '')
  const [format, setFormat] = useState<BookFormat>(initial.format ?? 'print')
  const [language, setLanguage] = useState(initial.language ?? '')
  const pagesAreANumber = /^\d*$/.test(pages.trim())
  const fields: [string, string, (value: string) => void][] = [
    ['title', title, setTitle],
    ['translators, separated by commas', translators, setTranslators],
    ['publisher', publisher, setPublisher],
    ['year', year, setYear],
    ['pages', pages, setPages],
    ['isbn', isbn, setIsbn],
    ['language, as fin or eng', language, setLanguage]
  ]
  return (
    <form
      className={styles.section}
      onSubmit={(event) => {
        event.preventDefault()
        if (!pagesAreANumber) return
        onChoose({
          title: title.trim(),
          translators: listOf(translators),
          publisher: publisher.trim(),
          year: year.trim(),
          pages: Number(pages.trim()),
          isbn: isbn.trim(),
          format,
          language: language.trim()
        })
      }}
    >
      {fields.map(([placeholder, value, set]) => (
        <input
          key={placeholder}
          className={styles.tagInput}
          value={value}
          placeholder={placeholder}
          onChange={(event) => set(event.target.value)}
        />
      ))}
      <div className={styles.chips}>
        {BOOK_FORMATS.map((f) => (
          <button
            key={f}
            type="button"
            className={styles.chip}
            aria-pressed={f === format}
            onClick={() => setFormat(f)}
          >
            {f}
          </button>
        ))}
      </div>
      {!pagesAreANumber && <p className={styles.problem}>pages is a whole number</p>}
      <button
        type="submit"
        className={styles.add}
        disabled={disabled || !title.trim() || !pagesAreANumber}
      >
        this is my edition
      </button>
    </form>
  )
}

type EditionTool = 'none' | 'search' | 'type'

const Edition = ({
  bookId,
  page,
  onPage
}: {
  bookId: number
  page: EditionPage
  onPage: (page: EditionPage) => void
}) => {
  const { outcome, run } = useOutcome()
  const [tool, setTool] = useState<EditionTool>('none')
  const choose = async (said: string, choice: Parameters<typeof chooseBookEdition>[1]) => {
    const chosen = await run(
      said,
      () => chooseBookEdition(bookId, choice),
      () => NOTHING_TO_SAY
    )
    if (chosen) {
      onPage(chosen)
      setTool('none')
    }
  }
  return (
    <Section label="edition">
      <p className={styles.note}>{standingInWords(page)}</p>
      {editionLines(page.edition).map((line) => (
        <p key={line} className={styles.note}>
          {line}
        </p>
      ))}
      {page.suggested && (
        <>
          <p className={styles.note}>finna has this isbn as</p>
          {editionLines(page.suggested).map((line) => (
            <p key={line} className={styles.note}>
              {line}
            </p>
          ))}
        </>
      )}
      <div className={styles.chips}>
        {page.standing === 'guessed' && (
          <button
            type="button"
            className={styles.chip}
            disabled={isBusy(outcome)}
            onClick={() => choose('edition confirmed', { confirm: 'suggested' })}
          >
            {page.suggested ? 'this is my edition: finna’s' : 'this is my edition'}
          </button>
        )}
        <button
          type="button"
          className={styles.chip}
          aria-pressed={tool === 'search'}
          onClick={() => setTool(tool === 'search' ? 'none' : 'search')}
        >
          search for another
        </button>
        <button
          type="button"
          className={styles.chip}
          aria-pressed={tool === 'type'}
          onClick={() => setTool(tool === 'type' ? 'none' : 'type')}
        >
          type one in
        </button>
      </div>
      {tool === 'search' && (
        <BookSearch
          initialQuery={page.edition.isbn ?? page.edition.title}
          onPick={(result) => choose(`edition: ${result.title}`, { ref: result.ref })}
        />
      )}
      {tool === 'type' && (
        <TypedEditionForm
          initial={page.edition}
          disabled={isBusy(outcome)}
          onChoose={(typed) => choose(`edition: ${typed.title}`, { typed })}
        />
      )}
      <OutcomeNote outcome={outcome} />
    </Section>
  )
}

const SHARED_TITLES: { field: SharedTitleField; label: string; placeholder: string }[] = [
  { field: 'title', label: 'title', placeholder: 'title of this version, as the edition has it' },
  { field: 'english_title', label: 'english title', placeholder: 'english title' },
  { field: 'original_title', label: 'original title', placeholder: 'original title' },
  { field: 'first_published', label: 'first year', placeholder: 'first year, as 1915' }
]

const sharedBy = (versions: number) =>
  versions > 1 ? `titles, all but the first shared by its ${versions} versions` : 'titles'

const WorkTitles = ({
  bookId,
  initial,
  versions
}: {
  bookId: number
  initial: SharedTitles
  versions: number
}) => {
  const { outcome, run } = useOutcome()
  const [saved, setSaved] = useState(initial)
  const [drafts, setDrafts] = useState(initial)
  const commit = async (field: SharedTitleField, label: string) => {
    const draft = drafts[field]?.trim() ?? ''
    if (isBusy(outcome) || draft === (saved[field] ?? '')) return
    const titles = await run(
      `${label} saved`,
      () => changeSharedTitles(bookId, { [field]: draft === '' ? null : draft }),
      () => NOTHING_TO_SAY
    )
    if (titles) {
      setSaved(titles)
      setDrafts(titles)
    }
  }
  return (
    <Section label={sharedBy(versions)}>
      {SHARED_TITLES.map(({ field, label, placeholder }) => (
        <input
          key={field}
          className={styles.tagInput}
          value={drafts[field] ?? ''}
          placeholder={placeholder}
          aria-label={label}
          onChange={(event) => setDrafts({ ...drafts, [field]: event.target.value })}
          onBlur={() => commit(field, label)}
          onKeyDown={(event) => {
            if (event.key === 'Enter') commit(field, label)
          }}
        />
      ))}
      <OutcomeNote outcome={outcome} />
    </Section>
  )
}

type Finding =
  | { state: 'idle' }
  | { state: 'finding'; query: string }
  | { state: 'found'; query: string; books: BookNamed[] }
  | { state: 'failed'; query: string; error: string }

const isAskedAlready = (finding: Finding, query: string) =>
  finding.state === 'finding' || (finding.state === 'found' && finding.query === query)

const BookFinder = ({
  except,
  action,
  disabled,
  onFind
}: {
  except: number[]
  action: string
  disabled: boolean
  onFind: (book: BookNamed) => void
}) => {
  const [query, setQuery] = useState('')
  const [finding, setFinding] = useState<Finding>({ state: 'idle' })
  const find = async () => {
    const wanted = query.trim()
    if (!wanted || isAskedAlready(finding, wanted)) return
    setFinding({ state: 'finding', query: wanted })
    try {
      const found = await findBooks(wanted)
      setFinding(
        'saved' in found
          ? {
              state: 'found',
              query: wanted,
              books: found.saved.filter((b) => !except.includes(b.bookId))
            }
          : { state: 'failed', query: wanted, error: found.refused }
      )
    } catch (error) {
      setFinding({ state: 'failed', query: wanted, error: String(error) })
    }
  }
  return (
    <div className={styles.section}>
      <input
        className={styles.tagInput}
        value={query}
        placeholder="find a book in your log"
        onChange={(event) => setQuery(event.target.value)}
        onKeyDown={(event) => {
          if (event.key === 'Enter') find()
        }}
        onBlur={find}
      />
      {finding.state === 'finding' && <p className={styles.note}>finding…</p>}
      {finding.state === 'failed' && <p className={styles.problem}>{finding.error}</p>}
      {finding.state === 'found' && (
        <div className={styles.chips}>
          {finding.books.map((book) => (
            <button
              key={book.bookId}
              type="button"
              className={styles.chip}
              disabled={disabled}
              onClick={() => onFind(book)}
            >
              {action} {book.title}
            </button>
          ))}
          {finding.books.length === 0 && <p className={styles.note}>no book of that title</p>}
        </div>
      )}
    </div>
  )
}

type VersionTool = 'none' | 'add' | 'same-work'

const Versions = ({
  bookId,
  page,
  onPage,
  onBook,
  onOpen
}: {
  bookId: number
  page: EditionPage
  onPage: (page: EditionPage) => void
  onBook: (book: BookSubject) => void
  onOpen: (itemId: number) => void
}) => {
  const { outcome, run } = useOutcome()
  const [tool, setTool] = useState<VersionTool>('none')
  const standing = versionStandingOf(page, bookId)
  const others = page.versions.filter((v) => v.bookId !== bookId)

  const joinTheWorkOf = async (other: BookNamed) => {
    const decided = await run(
      `same work as ${other.title}`,
      () => decideBookWork(bookId, { decision: 'same-work-as', bookId: other.bookId }),
      (answered) => answered.problems
    )
    if (decided) {
      onBook(decided.book)
      setTool('none')
    }
  }

  const takeIntoThisWork = async (other: BookNamed) => {
    const decided = await run(
      `${other.title}, already in your log, is now a version of this work`,
      () => joinThisWork(bookId, other.bookId),
      (answered) => answered.problems
    )
    if (decided) {
      onBook(decided.book)
      setTool('none')
    }
  }

  const addVersion = async (choice: BookChoice) => {
    if ('itemId' in choice) {
      await takeIntoThisWork({ bookId: choice.itemId, title: choice.title })
      return
    }
    const added = await run(
      ({ added: { arrival } }) =>
        arrival === 'already-in-log'
          ? `${choice.title} was already in your log, so nothing was added`
          : `${choice.title} added as another version`,
      () => addBookVersion(bookId, choice.source),
      () => NOTHING_TO_SAY
    )
    if (added) {
      onBook(added.book)
      setTool('none')
    }
  }

  const separate = async () => {
    const decided = await run(
      'a work of its own',
      () => decideBookWork(bookId, { decision: 'separate' }),
      (answered) => answered.problems
    )
    if (decided) onBook(decided.book)
  }

  const makeMain = async () => {
    const made = await run(
      'the main version now; it joins the bottom of its tier, reopen it to re-place it',
      () => makeMainVersion(bookId),
      () => NOTHING_TO_SAY
    )
    if (made) onPage(made)
  }

  return (
    <Section label="versions">
      {standing === 'other' && (
        <p className={styles.note}>
          not the main version: it keeps a tier but no place, and the main one stands for the work
          in lists
        </p>
      )}
      {others.length === 0 && <p className={styles.note}>the only version of its work</p>}
      {others.map((version) => (
        <p key={version.bookId} className={styles.note}>
          <Link
            href={`/admin/entries/${version.bookId}`}
            onClick={(event) => {
              if (!isPlainClick(event)) return
              event.preventDefault()
              onOpen(version.bookId)
            }}
          >
            {version.title}
          </Link>
          {[version.format, version.language, version.version === 'main' && 'main version']
            .filter(Boolean)
            .map((detail) => ` · ${detail}`)}
        </p>
      ))}
      <div className={styles.chips}>
        <button
          type="button"
          className={styles.chip}
          aria-pressed={tool === 'add'}
          onClick={() => setTool(tool === 'add' ? 'none' : 'add')}
        >
          add another version
        </button>
        <button
          type="button"
          className={styles.chip}
          aria-pressed={tool === 'same-work'}
          onClick={() => setTool(tool === 'same-work' ? 'none' : 'same-work')}
        >
          same work as…
        </button>
        {others.length > 0 && (
          <button
            type="button"
            className={styles.chip}
            disabled={isBusy(outcome)}
            onClick={separate}
          >
            separate
          </button>
        )}
        {standing === 'other' && (
          <button
            type="button"
            className={styles.chip}
            disabled={isBusy(outcome)}
            onClick={makeMain}
          >
            make this the main one
          </button>
        )}
      </div>
      {tool === 'add' && <BookPicker onChoose={addVersion} />}
      {tool === 'same-work' && (
        <BookFinder
          except={page.versions.map((v) => v.bookId)}
          action="same work as"
          disabled={isBusy(outcome)}
          onFind={joinTheWorkOf}
        />
      )}
      <OutcomeNote outcome={outcome} />
    </Section>
  )
}

const choiceOf = (content: EditionPage['contents'][number]): ContentChoice =>
  content.bookId !== undefined ? { bookId: content.bookId } : { title: content.title }

type ContentsTool = 'none' | 'book' | 'title' | 'read-in'

const Contents = ({
  bookId,
  page,
  onPage
}: {
  bookId: number
  page: EditionPage
  onPage: (page: EditionPage) => void
}) => {
  const { outcome, run } = useOutcome()
  const [tool, setTool] = useState<ContentsTool>('none')
  const [title, setTitle] = useState('')
  const current = page.contents.map(choiceOf)

  const save = async (said: string, contents: ContentChoice[]) => {
    const saved = await run(
      said,
      () => setBookContents(bookId, contents),
      () => NOTHING_TO_SAY
    )
    if (saved) {
      onPage(saved)
      setTool('none')
      setTitle('')
    }
  }

  const readIn = async (collection: BookNamed) => {
    const saved = await run(
      `read in ${collection.title}`,
      () => setReadIn(bookId, collection.bookId),
      () => NOTHING_TO_SAY
    )
    if (saved) {
      onPage(saved)
      setTool('none')
    }
  }

  const notReadIn = async () => {
    const saved = await run(
      'not read in a collection',
      () => clearReadIn(bookId),
      () => NOTHING_TO_SAY
    )
    if (saved) onPage(saved)
  }

  return (
    <Section label="contents and collections">
      {page.contents.length === 0 ? (
        <p className={styles.note}>no contents listed</p>
      ) : (
        <div className={styles.chips}>
          {page.contents.map((content, i) => (
            <button
              key={content.workId}
              type="button"
              className={styles.chip}
              aria-label={`remove ${content.title}`}
              disabled={isBusy(outcome)}
              onClick={() => save(`${content.title} removed`, current.toSpliced(i, 1))}
            >
              {content.title} ×
            </button>
          ))}
        </div>
      )}
      {page.alsoIn.length > 0 && (
        <p className={styles.note}>
          also in {page.alsoIn.map((collection) => collection.title).join(', ')}
        </p>
      )}
      <p className={styles.note}>
        {page.readIn ? `read in ${page.readIn.title}` : 'not read in a collection'}
      </p>
      <div className={styles.chips}>
        <button
          type="button"
          className={styles.chip}
          aria-pressed={tool === 'book'}
          onClick={() => setTool(tool === 'book' ? 'none' : 'book')}
        >
          contains a book
        </button>
        <button
          type="button"
          className={styles.chip}
          aria-pressed={tool === 'title'}
          onClick={() => setTool(tool === 'title' ? 'none' : 'title')}
        >
          contains a title
        </button>
        {page.readIn ? (
          <button
            type="button"
            className={styles.chip}
            disabled={isBusy(outcome)}
            onClick={notReadIn}
          >
            not read in a collection
          </button>
        ) : (
          <button
            type="button"
            className={styles.chip}
            aria-pressed={tool === 'read-in'}
            onClick={() => setTool(tool === 'read-in' ? 'none' : 'read-in')}
          >
            read in…
          </button>
        )}
      </div>
      {tool === 'book' && (
        <BookFinder
          except={[bookId]}
          action="contains"
          disabled={isBusy(outcome)}
          onFind={(book) => save(`contains ${book.title}`, [...current, { bookId: book.bookId }])}
        />
      )}
      {tool === 'read-in' && (
        <BookFinder except={[bookId]} action="read in" disabled={isBusy(outcome)} onFind={readIn} />
      )}
      {tool === 'title' && (
        <form
          className={styles.chips}
          onSubmit={(event) => {
            event.preventDefault()
            if (title.trim())
              save(`contains ${title.trim()}`, [...current, { title: title.trim() }])
          }}
        >
          <input
            className={styles.tagInput}
            value={title}
            placeholder="a story or work it contains"
            onChange={(event) => setTitle(event.target.value)}
          />
          <button type="submit" className={styles.quiet} disabled={!title.trim()}>
            add
          </button>
        </form>
      )}
      <OutcomeNote outcome={outcome} />
    </Section>
  )
}

export const BookEditor = ({
  bookId,
  book,
  onBook,
  onOpen
}: {
  bookId: number
  book: BookSubject
  onBook: (book: BookSubject) => void
  onOpen: (itemId: number) => void
}) => {
  const { page, titles } = book
  const onPage = (next: EditionPage) => onBook({ ...book, page: next })
  return (
    <>
      <Edition bookId={bookId} page={page} onPage={onPage} />
      <WorkTitles
        key={`${page.workId}/${JSON.stringify(titles)}`}
        bookId={bookId}
        initial={titles}
        versions={page.versions.length}
      />
      <Versions bookId={bookId} page={page} onPage={onPage} onBook={onBook} onOpen={onOpen} />
      <Contents bookId={bookId} page={page} onPage={onPage} />
    </>
  )
}
