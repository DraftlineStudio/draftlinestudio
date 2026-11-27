import { useMemo, useState } from 'react'
import type { BookData, Character } from '../../types/draftline'
import { narratorPromptState, narratorPromptKey } from './narratorPrompt'
import { dismissObservation, useDismissedSet } from '../tools/Analysis/shared'

interface Props {
  book: BookData
  characters: Character[]
  busy: boolean
  onAssign: (characterId: string) => void
}

// The first-person prompt: shown when the fact ledger measured first-person
// narration and the story bible has no narrator assigned yet.
export default function NarratorCallout({ book, characters, busy, onAssign }: Props) {
  const dismissed = useDismissedSet(book)
  const prompt = useMemo(() => narratorPromptState(book, dismissed), [book, dismissed])
  const [choice, setChoice] = useState<string | null>(null)
  if (!prompt) return null
  // A pick is only honored while that character still exists, so a deleted
  // character or a book switch can never assign a dangling ID.
  const chosen = choice && characters.some(c => c.id === choice) ? choice : null
  const picked = chosen ?? prompt.character?.id ?? ''
  return (
    <div className="chars-narrator-callout" title="Assigning the narrator credits “I” with scenes and relationships">
      <span className="chars-narrator-text">
        This story reads as first-person
        {prompt.character
          ? ` — it sounds like ${prompt.character.name} is telling it.`
          : characters.length
            ? ' — who is telling it?'
            : ' — detect or add your characters, then assign the narrator.'}
      </span>
      {characters.length > 0 && (
        <>
          <select className="dialog-select" aria-label="Narrator" value={picked} onChange={e => setChoice(e.target.value)}>
            <option value="">Choose the narrator…</option>
            {characters.map(c => <option key={c.id} value={c.id}>{c.name}</option>)}
          </select>
          <button className="tool-card-btn" disabled={busy || !picked} onClick={() => onAssign(picked)}>
            Set narrator
          </button>
        </>
      )}
      <button className="tool-card-btn secondary" onClick={() => dismissObservation(book, narratorPromptKey(prompt.suggested))}>
        Not now
      </button>
    </div>
  )
}
