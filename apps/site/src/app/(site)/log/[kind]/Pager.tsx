import Link from 'next/link'
import type { Reach } from '../../../../lib/log/public-api'
import logStyles from '../components/log.module.css'

const FIRST_NUMBERED_PAGE = 2

export const pageOf = (page: string) => {
  const number = Number(page)
  return Number.isInteger(number) && number >= FIRST_NUMBERED_PAGE && String(number) === page
    ? number
    : undefined
}

export const pageHref = (base: string, page: number) => (page === 1 ? base : `${base}/page/${page}`)

export type Paging = { kind: string; reach: Reach; base: string; page: number; pages: number }

export const Pager = ({ base, page, pages, search }: Paging & { search: string }) => {
  if (pages <= 1) return null
  const hrefOf = (to: number) => pageHref(base, to) + search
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
