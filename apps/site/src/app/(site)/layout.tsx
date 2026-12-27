import Layout from '../../components/Layout'
import { PageViewCounter } from '../../components/PageViewCounter'

export default function SiteLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <Layout>
      {children}
      <PageViewCounter />
    </Layout>
  )
}
