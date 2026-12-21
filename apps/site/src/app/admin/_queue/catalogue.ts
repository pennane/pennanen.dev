import { TMDB_TYPE_OF_SOURCE, type Kind, type TMDBType } from '../../../lib/log/types'

const IGDB_SOURCE = 'igdb'
const BOOK = 'book'

export type MatchCatalogue = { name: 'igdb' } | { name: 'tmdb'; tmdbType: TMDBType }

export type Catalogue = MatchCatalogue | { name: 'books' }

export const matchCatalogueOf = (kind: Kind): MatchCatalogue | undefined => {
  if (kind.identitySource === IGDB_SOURCE) return { name: 'igdb' }
  const tmdbType = TMDB_TYPE_OF_SOURCE[kind.identitySource ?? '']
  return tmdbType ? { name: 'tmdb', tmdbType } : undefined
}

export const catalogueOf = (kind: Kind): Catalogue | undefined =>
  kind.name === BOOK ? { name: 'books' } : matchCatalogueOf(kind)
