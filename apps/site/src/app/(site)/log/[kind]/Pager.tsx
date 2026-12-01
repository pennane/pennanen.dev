import Link from 'next/link'
import logStyles from '../components/log.module.css'

export const pageHref = (kind: string, page: number) =>
  page === 1 ? `/log/${kind}` : `/log/${kind}/page/${page}`

export type Paging = { kind: string; page: number; pages: number }

export const Pager = ({ kind, page, pages, search }: Paging & { search: string }) => {
  if (pages <= 1) return null
  const hrefOf = (to: number) => pageHref(kind, to) + search
  return (
    <nav className={logStyles.pager} aria-label="pages">
      {page > 1 ? <Link href={hrefOf(page - 1)}>← previous</Link> : <span />}
      <span>
        page {page} of {pages}
      </span>
      {page < pages ? <Link href={hrefOf(page + 1)}>next →</Link> : <span />}
    </nav>
  )
}
