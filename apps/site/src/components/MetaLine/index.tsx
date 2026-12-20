import { ArrowUpRight, LucideIcon } from 'lucide-react'
import { ReactNode } from 'react'
import { A } from '../A'
import styles from './meta-line.module.css'

export const Lede = ({ children }: { children: ReactNode }) => (
  <p className={styles.lede}>{children}</p>
)

export const MetaLine = ({ children }: { children: ReactNode }) => (
  <div className={styles.clip}>
    <p className={styles.meta}>{children}</p>
  </div>
)

export const MetaItem = ({ children }: { children: ReactNode }) => (
  <span className={styles.item}>{children}</span>
)

const isSpotify = (href: string) => href.includes('spotify.com')

const linkText = (href: string) => {
  if (!href.includes('://')) {
    return `pennanen.dev${href.replace(/\/index\.html$/, '')}`
  }

  const url = new URL(href)
  const host = url.host.replace(/^www\./, '')
  const pathname = url.pathname.replace(/\/$/, '')

  return host === 'github.com' ? pathname.slice(1) : host + pathname
}

export const MetaLink = ({
  href,
  icon: Icon,
  children
}: {
  href: string
  icon: LucideIcon
  children?: ReactNode
}) => {
  const external = href.includes('://')
  const label = children ?? (isSpotify(href) ? 'Spotify' : linkText(href))

  return (
    <span className={styles.item}>
      <Icon size={14} aria-hidden />
      <A href={href} {...(external && { rel: 'noreferrer', target: '_blank' })}>
        {label}
        {external && (
          <ArrowUpRight className={styles.arrow} size={12} strokeWidth={2.5} aria-hidden />
        )}
      </A>
    </span>
  )
}
