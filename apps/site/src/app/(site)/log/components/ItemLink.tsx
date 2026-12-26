import Link from 'next/link'
import type { ComponentProps } from 'react'

export type ItemLoading = 'when-seen' | 'when-clicked'

const PREFETCH: Record<ItemLoading, ComponentProps<typeof Link>['prefetch']> = {
  'when-seen': null,
  'when-clicked': false
}

type ItemLinkProps = Omit<ComponentProps<typeof Link>, 'prefetch'> & { loading?: ItemLoading }

export const ItemLink = ({ loading = 'when-clicked', ...props }: ItemLinkProps) => (
  <Link {...props} prefetch={PREFETCH[loading]} />
)
