import { JsonLd } from '../../../components/JsonLd'
import { ItemGroups } from '../../../components/ProjectGroups'
import { Gap, Stack } from '../../../components/Stack'
import { generateUncuratedProjectsJsonLd } from '../../../lib/json-ld'
import { getProjects } from '../../../lib/projects'
import { ProjectLink } from '../[project]/components/ProjectLink'
import styles from './page.module.css'

export default async function Page() {
  const projects = (await getProjects()).filter((p) => !p.featured)
  const jsonLd = generateUncuratedProjectsJsonLd(projects)

  return (
    <Stack className={styles.page} gap={Gap.xLarge} alignItems="stretch">
      <h1>{'rest of projects'}</h1>
      <ItemGroups
        items={projects}
        getDate={(x) => x.date}
        render={(project) => <ProjectLink project={project} key={project.id} />}
      />
      <JsonLd object={jsonLd} />
    </Stack>
  )
}
