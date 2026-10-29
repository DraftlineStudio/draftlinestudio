import { create } from 'zustand'
import type { Section } from '../types/draftline'

/** Where the writer was when the app dozed, so waking puts them back. */
export interface WakeSnapshot {
  section: Section
  index: number
  selection: number
}

interface DozeState {
  /** True while the window has been in the background long enough that the
   * workspace is torn down to free memory. State lives in the stores, so the
   * rebuilt tree on wake shows exactly what was there. */
  dozing: boolean
  wakeSnapshot: WakeSnapshot | null
  enterDoze: (snapshot: WakeSnapshot | null) => void
  wake: () => void
  clearWakeSnapshot: () => void
}

export const useDozeStore = create<DozeState>()(set => ({
  dozing: false,
  wakeSnapshot: null,
  enterDoze: snapshot => set({ dozing: true, wakeSnapshot: snapshot }),
  wake: () => set({ dozing: false }),
  clearWakeSnapshot: () => set({ wakeSnapshot: null }),
}))
