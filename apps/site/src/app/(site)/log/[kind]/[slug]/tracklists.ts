export type EditionLabel = {
  title: string
  year: string | undefined
  tracks: number
  link: string
}

export type Tracklists<Part> = { title: string } & (
  | { shape: 'one'; parts: Part[] }
  | { shape: 'editions'; editions: { label: EditionLabel; parts: Part[] }[] }
)

export const mapTracklists = <Part, Shown>(
  tracklists: Tracklists<Part>,
  show: (parts: Part[]) => Shown[]
): Tracklists<Shown> =>
  tracklists.shape === 'one'
    ? { title: tracklists.title, shape: 'one', parts: show(tracklists.parts) }
    : {
        title: tracklists.title,
        shape: 'editions',
        editions: tracklists.editions.map(({ label, parts }) => ({ label, parts: show(parts) }))
      }

export const everyPartOf = <Part>(tracklists: Tracklists<Part>): Part[] =>
  tracklists.shape === 'one' ? tracklists.parts : tracklists.editions.flatMap(({ parts }) => parts)
