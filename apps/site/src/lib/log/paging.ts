export const LISTED_AT_MOST = 100

export const ITEMS_PER_CHUNK = 500

export const pagesOf = (count: number) => Math.max(1, Math.ceil(count / LISTED_AT_MOST))

export const chunksOf = (count: number) => Math.ceil(count / ITEMS_PER_CHUNK)

export const MOST_CHUNKS = 20
