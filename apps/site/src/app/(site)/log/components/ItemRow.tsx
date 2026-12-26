import { bannerShapeOf, itemPath, statusLabel, type ListedItem } from '../../../../lib/log/present'
import { Scores } from './Scores'
import { Tags } from './Tags'
import { Thumb } from './Thumb'
import styles from './log.module.css'
import { ItemLink, type ItemLoading } from './ItemLink'

type ItemRowProps = { item: ListedItem; loading?: ItemLoading }

export const ItemRow = ({ item, loading }: ItemRowProps) => (
  <li className={styles.row}>
    <ItemLink
      href={itemPath(item)}
      loading={loading}
      className={styles.thumb}
      data-shape={item.banner?.shape}
      tabIndex={-1}
      aria-hidden
    >
      <Thumb item={item} />
    </ItemLink>
    <div className={styles.rowBody}>
      <ItemLink href={itemPath(item)} loading={loading}>
        <h4>{item.title}</h4>
      </ItemLink>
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

type ItemListProps = { items: ListedItem[]; loading?: ItemLoading }

export const ItemList = ({ items, loading }: ItemListProps) => (
  <ul className={styles.list} data-shape={bannerShapeOf(items)}>
    {items.map((item) => (
      <ItemRow key={`${item.kind}/${item.slug}`} item={item} loading={loading} />
    ))}
  </ul>
)
