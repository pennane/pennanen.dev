export const KINDS_CRAWLERS_SKIP = ['track', 'artist', 'album']

export const crawlersSkip = (kind: string) => KINDS_CRAWLERS_SKIP.includes(kind)
