import type { Metadata } from 'next'
import { A } from '../../../components/A'
import { Gap, Stack } from '../../../components/Stack'
import styles from './page.module.css'

export const metadata: Metadata = {
  title: 'Privacy | Arttu Pennanen',
  description: 'What pennanen.dev counts about visits, and what it does not.'
}

export default function Privacy() {
  return (
    <Stack className={styles.page} gap={Gap.large} alignItems="stretch">
      <h1>{'privacy'}</h1>
      <p>
        I count page views to see which of my projects get used. The counter is{' '}
        <A href="https://www.goatcounter.com/" rel="noreferrer" target="_blank">
          GoatCounter
        </A>
        , running on my own server in Germany.
      </p>
      <p>
        Each view is stored as the page, time, referring site, browser, operating system, screen
        size and country.
      </p>
      <p>
        The counter does not use cookies. The country is looked up from the IP address, which is not
        saved.
      </p>
      <p>Some projects also count when they are used, for example when a song is played.</p>
      <p>
        Opening{' '}
        <A href="https://stats.pennanen.dev/ignore-me" rel="noreferrer" target="_blank">
          this link
        </A>{' '}
        stops the counting in that browser. It saves one cookie to remember that.
      </p>
      <p>
        Any questions, ask on{' '}
        <A href="https://github.com/pennane" rel="noreferrer" target="_blank">
          GitHub
        </A>
        .
      </p>
    </Stack>
  )
}
