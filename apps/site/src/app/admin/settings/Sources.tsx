'use client'

import Link from 'next/link'
import { useRouter } from 'next/navigation'
import { useState } from 'react'
import {
  BOOK_EXPORT_FIELD,
  BOOK_FACTS_SYNC,
  LETTERBOXD_EXPORT_FIELD,
  SPOTIFY_HISTORY_SYNC
} from '../../../lib/log/syncs'
import type { SpotifyConnection, SpotifyHistoryRow, SyncReport } from '../../../lib/log/types'
import { useSync } from '../_sync/useSync'
import {
  addSpotifyHistory,
  importLetterboxdExport,
  importStoryGraphExport,
  startSync,
  type BookImport,
  type BooksWaiting
} from '../actions'
import { Section } from './Settings'
import styles from './settings.module.css'

const countsOf = (report: SyncReport) =>
  Object.entries(report.counts)
    .map(([count, n]) => `${n} ${count}`)
    .join(', ')

const summaryOf = (report: SyncReport) => {
  switch (report.state) {
    case 'never-ran':
      return 'never ran'
    case 'running':
      return `running… ${countsOf(report)}`
    case 'failed':
      return `failed: ${report.problems.at(-1) ?? ''}`
    case 'succeeded':
      return `${report.finishedAt?.slice(0, 16).replace('T', ' ')} · ${countsOf(report) || 'nothing to do'}`
  }
}

const SyncRow = ({ initial }: { initial: SyncReport }) => {
  const { report = initial, start } = useSync(initial.name, initial)
  return (
    <div className={styles.row}>
      <span className={styles.rowKey}>{report.name}</span>
      <span className={styles.hint} title={report.problems.join('\n')}>
        {summaryOf(report)}
      </span>
      <button type="button" disabled={report.state === 'running'} onClick={start}>
        run
      </button>
    </div>
  )
}

type Import =
  | { state: 'waiting' }
  | { state: 'importing' }
  | { state: 'imported'; report: SyncReport }
  | { state: 'failed'; error: string }

const LetterboxdExport = () => {
  const [result, setResult] = useState<Import>({ state: 'waiting' })
  const router = useRouter()

  const upload = async (file: File) => {
    setResult({ state: 'importing' })
    const form = new FormData()
    form.set(LETTERBOXD_EXPORT_FIELD, file)
    try {
      setResult({ state: 'imported', report: await importLetterboxdExport(form) })
      router.refresh()
    } catch (error) {
      setResult({ state: 'failed', error: String(error) })
    }
  }

  return (
    <Section
      label="letterboxd export"
      hint="the zip from letterboxd settings → data. brings in films marked watched without a diary entry; the sync sees only the watchlist and diary"
    >
      <input
        type="file"
        accept=".zip,application/zip"
        disabled={result.state === 'importing'}
        onChange={(event) => {
          const file = event.target.files?.[0]
          if (file) upload(file)
        }}
      />
      {result.state === 'importing' && <p className={styles.hint}>importing…</p>}
      {result.state === 'failed' && <p className={styles.hint}>{result.error}</p>}
      {result.state === 'imported' && (
        <p className={styles.hint} title={result.report.problems.join('\n')}>
          {countsOf(result.report)}
          {result.report.problems.length > 0 && `, ${result.report.problems.length} problems`}. tmdb
          matching runs next.
        </p>
      )}
    </Section>
  )
}

type BookUpload =
  | { state: 'waiting' }
  | { state: 'importing' }
  | { state: 'imported'; imported: BookImport }
  | { state: 'refused'; error: string; problems: string[] }

const waitingLines = ({ held, unclear, unchecked }: BooksWaiting) =>
  [
    held > 0 && `${held} held back`,
    unclear > 0 && `${unclear} with an unclear author`,
    unchecked > 0 && `${unchecked} with titles to check`
  ].filter((line): line is string => typeof line === 'string')

const ProblemLines = ({ problems }: { problems: string[] }) =>
  problems.length > 0 && (
    <ul className={styles.problems}>
      {problems.map((problem) => (
        <li key={problem}>{problem}</li>
      ))}
    </ul>
  )

const ImportedBooks = ({ imported: { report, waiting } }: { imported: BookImport }) => {
  const waits = waitingLines(waiting)
  return (
    <>
      <p className={styles.hint}>
        {report.state === 'failed' && 'the import failed. '}
        {countsOf(report) || 'nothing counted'}. {BOOK_FACTS_SYNC} looks up titles and authors next.
      </p>
      <ProblemLines problems={report.problems} />
      {waits.length > 0 && (
        <p className={styles.hint}>
          {waits.join(', ')}: <Link href="/admin/books">settle them</Link>
        </p>
      )}
    </>
  )
}

const StoryGraphExport = () => {
  const [upload, setUpload] = useState<BookUpload>({ state: 'waiting' })
  const router = useRouter()

  const send = async (file: File) => {
    setUpload({ state: 'importing' })
    const form = new FormData()
    form.set(BOOK_EXPORT_FIELD, file)
    try {
      const answered = await importStoryGraphExport(form)
      setUpload(
        'saved' in answered
          ? { state: 'imported', imported: answered.saved }
          : { state: 'refused', error: answered.refused, problems: answered.problems }
      )
      router.refresh()
    } catch (error) {
      setUpload({ state: 'refused', error: String(error), problems: [] })
    }
  }

  return (
    <Section
      label="storygraph export"
      hint="the csv from storygraph → manage account → export. the same file again changes nothing"
    >
      <input
        type="file"
        accept=".csv,text/csv"
        disabled={upload.state === 'importing'}
        onChange={(event) => {
          const file = event.target.files?.[0]
          if (file) send(file)
        }}
      />
      {upload.state === 'importing' && <p className={styles.hint}>importing…</p>}
      {upload.state === 'refused' && (
        <>
          <p className={styles.error}>{upload.error}</p>
          <ProblemLines problems={upload.problems} />
        </>
      )}
      {upload.state === 'imported' && <ImportedBooks imported={upload.imported} />}
    </Section>
  )
}

const HISTORY_ROWS_PER_REQUEST = 4000

type HistoryUpload =
  | { state: 'waiting' }
  | { state: 'sending'; sent: number; total: number }
  | { state: 'started' }
  | { state: 'failed'; error: string }

const historyRowsOf = async (file: File): Promise<SpotifyHistoryRow[]> =>
  (JSON.parse(await file.text()) as SpotifyHistoryRow[]).map((row) => ({
    ts: row.ts,
    ms_played: row.ms_played,
    master_metadata_track_name: row.master_metadata_track_name,
    spotify_track_uri: row.spotify_track_uri
  }))

const chunksOf = <T,>(items: T[], size: number) =>
  Array.from({ length: Math.ceil(items.length / size) }, (_, i) =>
    items.slice(i * size, (i + 1) * size)
  )

const SpotifyHistory = () => {
  const [upload, setUpload] = useState<HistoryUpload>({ state: 'waiting' })
  const router = useRouter()

  const send = async (files: File[]) => {
    try {
      const rows = (await Promise.all(files.map(historyRowsOf))).flat()
      let sent = 0
      setUpload({ state: 'sending', sent, total: rows.length })
      for (const chunk of chunksOf(rows, HISTORY_ROWS_PER_REQUEST)) {
        await addSpotifyHistory(chunk)
        sent += chunk.length
        setUpload({ state: 'sending', sent, total: rows.length })
      }
      await startSync(SPOTIFY_HISTORY_SYNC)
      setUpload({ state: 'started' })
      router.refresh()
    } catch (error) {
      setUpload({ state: 'failed', error: String(error) })
    }
  }

  return (
    <Section
      label="spotify history"
      hint="every Streaming_History_Audio_*.json from the extended streaming history export. plays from before the hourly sync began; once is enough"
    >
      <input
        type="file"
        multiple
        accept=".json,application/json"
        disabled={upload.state === 'sending'}
        onChange={(event) => {
          const files = [...(event.target.files ?? [])]
          if (files.length > 0) send(files)
        }}
      />
      {upload.state === 'sending' && (
        <p className={styles.hint}>
          sending {upload.sent} of {upload.total} rows…
        </p>
      )}
      {upload.state === 'started' && (
        <p className={styles.hint}>sent. {SPOTIFY_HISTORY_SYNC} under syncs is importing them</p>
      )}
      {upload.state === 'failed' && <p className={styles.hint}>{upload.error}</p>}
    </Section>
  )
}

const SPOTIFY_OUTCOME_MESSAGES: Record<string, string> = {
  connected: 'connected',
  refused: 'spotify refused the connection; try again',
  failed: 'connecting failed; try again'
}

const SPOTIFY_CONNECT_PATH = '/admin/spotify/connect'

const SpotifyConnect = ({
  connection,
  outcome
}: {
  connection: SpotifyConnection
  outcome?: string
}) => (
  <Section label="spotify">
    {connection === 'not-configured' && (
      <p className={styles.hint}>
        set SPOTIFY_CLIENT_ID and SPOTIFY_CLIENT_SECRET on the log service
      </p>
    )}
    {connection === 'not-connected' && <a href={SPOTIFY_CONNECT_PATH}>connect</a>}
    {connection === 'connected' && (
      <p className={styles.hint}>
        connected · <a href={SPOTIFY_CONNECT_PATH}>reconnect</a>
      </p>
    )}
    {outcome && SPOTIFY_OUTCOME_MESSAGES[outcome] && (
      <p className={styles.hint}>{SPOTIFY_OUTCOME_MESSAGES[outcome]}</p>
    )}
  </Section>
)

export const SourcesForm = ({
  reports,
  spotifyConnection,
  spotifyOutcome
}: {
  reports: SyncReport[]
  spotifyConnection: SpotifyConnection
  spotifyOutcome?: string
}) => (
  <article className={styles.kind}>
    <h2 className={styles.kindName}>sources</h2>
    <Section label="syncs" hint="each runs nightly; run one now when you can't wait">
      {reports.map((report) => (
        <SyncRow key={report.name} initial={report} />
      ))}
    </Section>
    <SpotifyConnect connection={spotifyConnection} outcome={spotifyOutcome} />
    {spotifyConnection === 'connected' && <SpotifyHistory />}
    <LetterboxdExport />
    <StoryGraphExport />
  </article>
)
