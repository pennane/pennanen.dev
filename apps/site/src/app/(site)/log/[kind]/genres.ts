import type { Genre, GenrePart, GenreTree } from '../../../../lib/log/types'

export type Block =
  | { kind: 'opens'; key: string; name: string; part: GenrePart; inside: GenrePart[] }
  | { kind: 'shows'; key: string; name: string; part: GenrePart }
  | { kind: 'itself'; key: string; name: string; part: GenrePart }

export type Focus = { name: string; part: GenrePart }

const LABELLED_SHARE_OF_BAND = 0.06

const WHOLE_PERCENT_FROM = 0.095

export const childrenOf = (tree: GenreTree, parent: string | undefined): Genre[] =>
  tree.genres.filter((genre) => genre.parent === parent)

const genreNamed = (tree: GenreTree, name: string | undefined) =>
  tree.genres.find((genre) => genre.name === name)

const blockOf = (tree: GenreTree, genre: Genre): Block => {
  const inside = childrenOf(tree, genre.name)
  return inside.length > 0
    ? { kind: 'opens', key: genre.name, name: genre.name, part: genre, inside }
    : { kind: 'shows', key: genre.name, name: genre.name, part: genre }
}

const itselfOf = (genre: Genre | undefined): Block[] =>
  genre?.itself
    ? [
        {
          kind: 'itself',
          key: `${genre.name} (other)`,
          name: `${genre.name} (other)`,
          part: genre.itself
        }
      ]
    : []

export const pathTo = (tree: GenreTree, name: string | null): string[] => {
  const path: string[] = []
  for (let at = genreNamed(tree, name ?? undefined); at; at = genreNamed(tree, at.parent)) {
    if (path.includes(at.name)) break
    path.unshift(at.name)
  }
  return path
}

export const blocksIn = (tree: GenreTree, path: string[]): Block[] => {
  const current = genreNamed(tree, path.at(-1))
  return [
    ...childrenOf(tree, current?.name).map((genre) => blockOf(tree, genre)),
    ...itselfOf(current)
  ].toSorted((a, b) => b.part.plays - a.part.plays)
}

export const focusOf = (
  tree: GenreTree,
  blocks: Block[],
  path: string[],
  picked: string | undefined
): Focus | undefined => {
  const block = blocks.find((b) => b.key === picked)
  if (block) return { name: block.name, part: block.part }
  const current = genreNamed(tree, path.at(-1))
  return current && { name: current.name, part: current }
}

export const shareText = (plays: number, of: number) => {
  const share = of > 0 ? plays / of : 0
  return share >= WHOLE_PERCENT_FROM
    ? `${Math.round(share * 100)}%`
    : `${(share * 100).toFixed(1)}%`
}

const playsIn = (blocks: { plays: number }[]) => blocks.reduce((sum, block) => sum + block.plays, 0)

export const isLabelled = (part: GenrePart, blocks: Block[]) =>
  part.plays >= playsIn(blocks.map((block) => block.part)) * LABELLED_SHARE_OF_BAND
