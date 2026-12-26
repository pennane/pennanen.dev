import Link from 'next/link'
import type { ComponentProps } from 'react'

type ItemLinkProps = Omit<ComponentProps<typeof Link>, 'prefetch'>

export const ItemLink = (props: ItemLinkProps) => <Link {...props} prefetch={false} />
