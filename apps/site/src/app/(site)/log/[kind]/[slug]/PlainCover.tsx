import type { PlainCoverText } from '../../../../../lib/log/present'
import styles from './item.module.css'

export type CoverPlace = 'page' | 'tile' | 'thumb'

export const PlainCover = ({ cover, place }: { cover: PlainCoverText; place: CoverPlace }) => (
  <div className={styles.plainCover} data-place={place} aria-hidden>
    <span className={styles.plainCoverTitle}>{cover.title}</span>
    {cover.author && <span className={styles.plainCoverAuthor}>{cover.author}</span>}
    {cover.picture && (
      <img className={styles.plainCoverPicture} src={cover.picture} alt="" loading="lazy" />
    )}
  </div>
)
