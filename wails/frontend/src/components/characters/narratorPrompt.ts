import type { BookData, Character } from '../../types/draftline'

// What the codex needs to render the first-person narrator prompt: the
// detection fired, nobody is assigned yet, and the writer hasn't dismissed it.
export interface NarratorPrompt {
  suggested: string
  character: Character | null
}

// The analysis engine suggests a display name that must resolve against the
// story bible before an ID can be written.
export function resolveNarratorCharacter(name: string, characters: Character[]): Character | null {
  const want = name.trim().toLowerCase()
  if (!want) return null
  for (const c of characters) {
    if (c.name.trim().toLowerCase() === want) return c
  }
  for (const c of characters) {
    if ((c.aliases || []).some(a => a.trim().toLowerCase() === want)) return c
  }
  return null
}

// Dismissals are keyed by the suggested name, so a new suggestion resurfaces
// the prompt while an unchanged one stays dismissed across re-runs.
export function narratorPromptKey(suggested: string): string {
  return `narrator\u0000${suggested.trim().toLowerCase()}`
}

// The banner claims the STORY reads first-person, so most analyzed chapters
// must carry the measurement — one epistolary or inner-monologue chapter in a
// third-person book stays silent.
function readsFirstPerson(book: BookData): boolean {
  const plotwalk = book.analysis?.plotwalk
  if (!plotwalk) return false
  const povChapters = new Set(
    (plotwalk.facts || []).filter(f => f.type === 'pov.first-person').map(f => f.chapter_index ?? 0),
  )
  if (!povChapters.size) return false
  const analyzed = Object.keys(plotwalk.chapter_hashes ?? {}).length
  return povChapters.size * 2 >= Math.max(1, analyzed)
}

export function narratorPromptState(
  book: BookData | null,
  dismissed: ReadonlySet<string>,
): NarratorPrompt | null {
  if (!book || !readsFirstPerson(book)) return null
  if (book.story_bible?.narrator_character_id) return null
  const suggested = book.analysis?.plotwalk?.suggested_narrator?.trim() ?? ''
  if (dismissed.has(narratorPromptKey(suggested))) return null
  return { suggested, character: resolveNarratorCharacter(suggested, book.story_bible?.characters ?? []) }
}
