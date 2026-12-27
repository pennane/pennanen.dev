'use client'

import { usePathname } from 'next/navigation'
import Script from 'next/script'
import { useEffect } from 'react'

const STATS_URL = 'https://stats.pennanen.dev'
const COUNT_ONLY_WHEN_CALLED = JSON.stringify({ no_onload: true })
const REFERRER_INSIDE_SITE = ''

type PageView = { path: string; title: string; referrer: string }

declare global {
  interface Window {
    goatcounter: { count: (pageView: PageView) => void } | undefined
  }
}

const countPageView = (pathname: string, referrer: string) =>
  window.goatcounter?.count({ path: window.location.host + pathname, title: '', referrer })

const countLandingPage = () => countPageView(window.location.pathname, document.referrer)

export const PageViewCounter = () => {
  const pathname = usePathname()

  useEffect(() => {
    countPageView(pathname, REFERRER_INSIDE_SITE)
  }, [pathname])

  return (
    <Script
      src={`${STATS_URL}/count.js`}
      data-goatcounter={`${STATS_URL}/count`}
      data-goatcounter-settings={COUNT_ONLY_WHEN_CALLED}
      onLoad={countLandingPage}
    />
  )
}
