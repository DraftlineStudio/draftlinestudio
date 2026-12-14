import { create } from 'zustand'
import { AnalyzeBook } from '../../wailsjs/go/main/App'
import { useBookStore } from './bookStore'
import { useAppStore } from './appStore'
import { graftAnalysis, isSameBook } from './analysisGraft'
import type { BookData } from '../types/draftline'

export type AnalysisState = 'idle' | 'stale' | 'running' | 'current' | 'error'

// Status-bar chips. Ephemeral frontend state (nothing persisted): 'plot' is
// driven by the Go pipeline's 'evidence' phase (fact/event indexing) and
// 'prose' by its 'story' phase (tempo/readability/keyword statistics).
export type AnalysisModule = 'characters' | 'plot' | 'prose'

export interface AnalysisProgressEvent {
  phase: 'characters' | 'relationships' | 'evidence' | 'story' | 'complete' | string
  message: string
  chapter_index?: number
  chapter_title?: string
  current: number
  total: number
  percent: number
}

interface AnalysisStore {
  state: AnalysisState
  progress: number
  message: string
  modules: Record<AnalysisModule, AnalysisState>
  error: string
  markStale: () => void
  clear: () => void
  receiveProgress: (event: AnalysisProgressEvent) => void
  run: () => Promise<void>
}

const idleModules = (): Record<AnalysisModule, AnalysisState> => ({
  characters: 'idle', plot: 'idle', prose: 'idle',
})

export const useAnalysisStore = create<AnalysisStore>((set, get) => ({
  state: 'idle',
  progress: 0,
  message: '',
  modules: idleModules(),
  error: '',

  markStale: () => set(current => {
    if (current.state === 'running') return current
    return {
      state: 'stale',
      progress: 0,
      message: 'Story analysis is out of date',
      error: '',
      modules: { characters: 'stale', plot: 'stale', prose: 'stale' },
    }
  }),

  clear: () => set({ state: 'idle', progress: 0, message: '', modules: idleModules(), error: '' }),

  receiveProgress: event => set(current => {
    const modules = { ...current.modules }
    if (event.phase === 'characters') modules.characters = 'running'
    if (event.phase === 'relationships') modules.characters = 'current'
    if (event.phase === 'evidence') {
      modules.characters = 'current'
      modules.plot = 'running'
    }
    if (event.phase === 'story' || event.phase === 'dialogue') {
      modules.characters = 'current'
      modules.plot = 'current'
      modules.prose = 'running'
    }
    if (event.phase === 'complete') {
      modules.characters = 'current'
      modules.plot = 'current'
      modules.prose = 'current'
    }
    // 'current' is only ever set by run() after the result is committed —
    // the complete event can outrace the commit across the Wails bridge.
    return {
      state: 'running',
      progress: Math.max(0, Math.min(100, event.percent || 0)),
      message: event.message,
      modules,
    }
  }),

  run: async () => {
    if (get().state === 'running') return
    if (!useAppStore.getState().settings.analysis_enabled) return
    const before = useBookStore.getState()
    if (!before.book) return
    const revision = before.analysisRevision
    set({
      state: 'running', progress: 1, message: 'Preparing manuscript analysis', error: '',
      modules: { characters: 'running', plot: 'stale', prose: 'stale' },
    })
    try {
      const result = await AnalyzeBook(before.book as any)
      const latest = useBookStore.getState()
      if (!isSameBook(before.book, latest.book)) {
        // A different book was opened mid-run; its analysis belongs to nobody.
        set({
          state: 'stale', progress: 0, message: 'A different book opened during analysis',
          modules: { characters: 'stale', plot: 'stale', prose: 'stale' },
        })
        return
      }
      if (!result.success || !result.book) {
        const message = result.error || 'Analysis failed'
        if (message.includes('analysis is already running')) {
          set({
            state: 'stale', progress: 0, message: 'Another analysis task is finishing; waiting to run again',
            modules: { characters: 'stale', plot: 'stale', prose: 'stale' },
          })
          setTimeout(() => { if (get().state === 'stale') void get().run() }, 5_000)
          return
        }
        throw new Error(message)
      }
      const graft = graftAnalysis(before.book, latest.book, result.book as unknown as BookData)
      if (graft.status === 'grafted') latest.updateBook(graft.book)
      if (graft.status === 'characters-changed' || latest.analysisRevision !== revision) {
        set({
          state: 'stale', progress: 0, message: 'Catching up on edits made during analysis', error: '',
          modules: { characters: 'stale', plot: 'stale', prose: 'stale' },
        })
        setTimeout(() => { if (get().state === 'stale') void get().run() }, 5_000)
        return
      }
      set({
        state: 'current', progress: 100, message: 'Story analysis current', error: '',
        modules: { characters: 'current', plot: 'current', prose: 'current' },
      })
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error)
      set({
        state: 'error', progress: 0, message: 'Story analysis failed', error: message,
        modules: { characters: 'error', plot: 'error', prose: 'error' },
      })
    }
  },
}))
