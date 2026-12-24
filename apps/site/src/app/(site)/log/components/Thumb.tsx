import type { ListedItem } from '../../../../lib/log/present'
import { PlainCover } from '../[kind]/[slug]/PlainCover'

export const Thumb = ({ item }: { item: ListedItem }) => {
  if (item.banner) return <img src={item.banner.url} alt="" loading="lazy" />
  if (item.cover) return <PlainCover cover={item.cover} place="thumb" />
  return null
}
