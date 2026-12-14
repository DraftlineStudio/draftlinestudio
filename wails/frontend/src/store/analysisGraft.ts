// Combines a backend result with whatever the writer did while it was being computed.

import type { BookData } from '../types/draftline'

export type GraftResult =
  | { status: 'grafted'; book: BookData }
  | { status: 'different-book' }
  | { status: 'characters-changed' }

const bookIdentity = (book: BookData) => `${book.file_path || ''}\u0000${book.metadata.created || ''}`

export const isSameBook = (a: BookData | null, b: BookData | null) =>
  a !== null && b !== null && bookIdentity(a) === bookIdentity(b)

/** Lay finished analysis over the open book, refusing when it would undo the writer's character work. */
export function graftAnalysis(started: BookData, latest: BookData | null, result: BookData): GraftResult {
  if (!latest || !isSameBook(started, latest)) return { status: 'different-book' }

  const before = started.analysis
  const now = latest.analysis
  if (
    latest.story_bible !== started.story_bible ||
    now?.entity_resolution !== before?.entity_resolution ||
    now?.evidence !== before?.evidence
  ) return { status: 'characters-changed' }

  const analysis = { ...result.analysis }
  if (now?.continuity !== before?.continuity) analysis.continuity = now?.continuity
  if (now?.style !== before?.style) {
    analysis.style = { ...analysis.style, decisions: now?.style?.decisions, ignored_words: now?.style?.ignored_words }
  }
  return {
    status: 'grafted',
    book: {
      ...latest,
      story_bible: result.story_bible,
      analysis,
      is_indexed: result.is_indexed,
      last_indexed: result.last_indexed,
    },
  }
}
