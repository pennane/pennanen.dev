import type { ListedItem } from '../../../../lib/log/present'
import { usePresentation } from '../components/PresentationContext'
import { setupOf, type Setup } from './setup'
import type { Listened } from './view'

export const useSetup = (items: ListedItem[], kind: string, listened: Listened): Setup =>
  setupOf(usePresentation(), items, kind, listened)
