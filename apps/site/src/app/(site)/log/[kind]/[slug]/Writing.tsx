import { Prose } from '../../components/Prose'
import { shownTake, type ShownTake } from '../../../../../lib/log/present'
import type { PublicItem } from '../../../../../lib/log/public-api'
import { Gap, Stack } from '../../../../../components/Stack'
import { WrapInBox } from '../../../../../components/WrapInBox'
import styles from './item.module.css'

const PARAGRAPH_BREAK = /\n\s*\n/

export const takesWorthShowing = (takes: PublicItem['takes']): ShownTake[] =>
  takes.map(shownTake).filter((take) => take.marks.length > 0 || take.text)

export const OutsideTakes = ({ takes }: { takes: PublicItem['takes'] }) => (
  <>
    {takesWorthShowing(takes).map((take) => (
      <section key={take.source} className={styles.take}>
        <Stack gap={Gap.medium} alignItems="stretch">
          <header>
            <WrapInBox>
              <h3>{take.source}</h3>
            </WrapInBox>
          </header>
          {take.marks.length > 0 && <p className={styles.takeMarks}>{take.marks.join(' ')}</p>}
          {take.text?.split(PARAGRAPH_BREAK).map((paragraph, i) => (
            <p key={i}>{paragraph}</p>
          ))}
        </Stack>
      </section>
    ))}
  </>
)

export const Visions = ({ prose }: { prose: string }) => (
  <section>
    <Stack gap={Gap.large} alignItems="stretch">
      <header>
        <WrapInBox>
          <h3>visions</h3>
        </WrapInBox>
      </header>
      <Prose markdown={prose} />
    </Stack>
  </section>
)
