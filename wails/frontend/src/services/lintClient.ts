import { LintBlocks } from '../../wailsjs/go/main/App'
import { types } from '../../wailsjs/go/models'
import { EventsOn } from '../../wailsjs/runtime/runtime'

export type LintKind = 'spelling' | 'grammar' | 'style'

export interface LintIssue {
  rule: string
  kind: LintKind
  from: number
  to: number
  message: string
  replacements: string[]
}

export interface LintBlockResult {
  id: string
  issues: LintIssue[]
}

export interface LintResult {
  epoch: number
  /** True when the engine configuration changed after this result was made,
   * so the caller should discard it and lint again. */
  stale: boolean
  spellReady: boolean
  results: LintBlockResult[]
}

let latestEpoch = 0

function noteEpoch(epoch: number): void {
  if (epoch > latestEpoch) latestEpoch = epoch
}

/** Lints editor blocks in Go. Issue offsets are UTF-16 code units into each
 * block's text exactly as submitted, so `blockStart + 1 + from` is a valid
 * editor position for the text the block had when the call was made. */
export async function lintBlocks(
  blocks: { id: string; text: string }[],
  mode: 'lint' | 'typography' = 'lint',
): Promise<LintResult> {
  const response = await LintBlocks(types.LintRequest.createFrom({ blocks, mode }))
  noteEpoch(response.epoch)
  return {
    epoch: response.epoch,
    stale: response.epoch < latestEpoch,
    spellReady: response.spell_ready,
    results: (response.results ?? []) as unknown as LintBlockResult[],
  }
}

type InvalidationListener = (epoch: number) => void

const invalidationListeners = new Set<InvalidationListener>()
let invalidationWired = false

/** Fires when the lint configuration changed in Go (settings save, dictionary
 * edit), so every cached result is stale and the chapter should re-lint. The
 * Wails subscription is app-wide and deliberately never torn down. */
export function onLintInvalidated(listener: InvalidationListener): () => void {
  if (!invalidationWired) {
    invalidationWired = true
    EventsOn('lint:invalidated', (epoch: number) => {
      noteEpoch(epoch)
      invalidationListeners.forEach(subscribed => subscribed(epoch))
    })
  }
  invalidationListeners.add(listener)
  return () => invalidationListeners.delete(listener)
}
