import { create } from 'zustand'
import type { LintIssue } from '../services/lintClient'

/** One linted block of the open chapter: the catalog entry the underlines,
 * the Proofread walk, and the context menu all read, so they can never
 * disagree about what is flagged. */
export interface LintedBlock {
  /** ProseMirror position of the block node; its text starts at blockFrom + 1. */
  blockFrom: number
  text: string
  issues: LintIssue[]
}

interface LintStore {
  blocks: LintedBlock[]
  /** Bumps on every publish so list consumers re-derive without deep compares. */
  revision: number
  setBlocks: (blocks: LintedBlock[]) => void
  clear: () => void
}

export const useLintStore = create<LintStore>(set => ({
  blocks: [],
  revision: 0,
  setBlocks: blocks => set(state => ({ blocks, revision: state.revision + 1 })),
  clear: () => set(state => ({ blocks: [], revision: state.revision + 1 })),
}))
