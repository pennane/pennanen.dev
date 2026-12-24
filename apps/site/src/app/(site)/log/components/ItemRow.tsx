import Link from 'next/link'
import { bannerShapeOf, itemPath, statusLabel, type ListedItem } from '../../../../lib/log/present'
import { Scores } from './Scores'
import { Tags } from './Tags'
import { Thumb } from './Thumb'
import styles from './log.module.css'

export const ItemRow = ({ item }: { item: ListedItem }) => (
  <li className={styles.row}>
    <Link
      href={itemPath(item)}
      className={styles.thumb}
      data-shape={item.banner?.shape}
      tabIndex={-1}
      aria-hidden
    >
      <Thumb item={item} />
    </Link>
    <div className={styles.rowBody}>
      <Link href={itemPath(item)}>
        <h4>{item.title}</h4>
      </Link>
      {item.subtitle && <p className={styles.rowSubtitle}>{item.subtitle}</p>}
      <div className={styles.rowMeta}>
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
        <Tags tags={item.tags} />
      </div>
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
