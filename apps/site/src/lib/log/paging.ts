export const LISTED_AT_MOST = 100

export const ITEMS_PER_CHUNK = 500

export const pagesOf = (count: number) => Math.max(1, Math.ceil(count / LISTED_AT_MOST))

export const chunksOf = (count: number) => Math.ceil(count / ITEMS_PER_CHUNK)

export const MOST_CHUNKS = 20

export const LOADED_AT_MOST = ITEMS_PER_CHUNK * MOST_CHUNKS

export const pageIn = <T>(items: T[], page: number) =>
  items.slice((page - 1) * LISTED_AT_MOST, page * LISTED_AT_MOST)
