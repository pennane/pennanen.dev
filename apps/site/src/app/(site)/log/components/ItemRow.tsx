import Image from 'next/image'
import Link from 'next/link'
import { bannerShapeOf, itemPath, statusLabel, type ListedItem } from '../../../../lib/log/present'
import { Scores } from './Scores'
import { Tags } from './Tags'
import styles from './log.module.css'

const THUMB_WIDTH = 96
const THUMB_HEIGHT = 45

export const ItemRow = ({ item }: { item: ListedItem }) => (
  <li className={styles.row}>
    <Link
      href={itemPath(item)}
      className={styles.thumb}
      data-shape={item.banner?.shape}
      tabIndex={-1}
      aria-hidden
    >
      {item.banner && (
        <Image alt="" src={item.banner.url} width={THUMB_WIDTH} height={THUMB_HEIGHT} unoptimized />
      )}
    </Link>
    <div className={styles.rowBody}>
      <Link href={itemPath(item)}>
        <h4>{item.title}</h4>
      </Link>
      {item.subtitle && <p className={styles.rowSubtitle}>{item.subtitle}</p>}
      <p className={styles.rowMeta}>
        {item.listedStatus && (
          <span className={styles.status}>{statusLabel(item.listedStatus)}</span>
        )}
        <Scores kind={item.kind} scores={item.scores} />
        {item.rowFacts.map((fact) => (
          <span key={fact.key} className={styles.score}>
            <span className={styles.axis}>{fact.name}</span>
            <span className={styles.word}>{fact.value}</span>
          </span>
        ))}
      </p>
      <Tags tags={item.tags} />
    </div>
  </li>
)

export const ItemList = ({ items }: { items: ListedItem[] }) => (
  <ul className={styles.list} data-shape={bannerShapeOf(items)}>
    {items.map((item) => (
      <ItemRow key={`${item.kind}/${item.slug}`} item={item} />
    ))}
  </ul>
)
