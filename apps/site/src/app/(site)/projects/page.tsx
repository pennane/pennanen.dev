import { JsonLd } from '../../../components/JsonLd'
import { ItemGroups } from '../../../components/ProjectGroups'
import { Gap, Stack } from '../../../components/Stack'
import { generateProjectsListingJsonLd } from '../../../lib/json-ld'
import { getProjects } from '../../../lib/projects'
import { ProjectLink } from '../[project]/components/ProjectLink'
import styles from './page.module.css'

const Page = async () => {
  const projects = await getProjects()
  const jsonLd = generateProjectsListingJsonLd(projects)

  return (
    <Stack className={styles.page} gap={Gap.xLarge} alignItems="stretch">
      <h1>{'stuff ive built'}</h1>
      <ItemGroups
        items={projects}
        getDate={(x) => x.date}
        render={(project) => <ProjectLink project={project} key={project.id} />}
      />
      <JsonLd object={jsonLd} />
    </Stack>
  )
}

export default Page
