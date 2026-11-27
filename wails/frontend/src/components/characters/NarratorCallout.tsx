import { useMemo, useState } from 'react'
import type { BookData, Character } from '../../types/draftline'
import { narratorPromptState, narratorPromptKey } from './narratorPrompt'
import { dismissObservation, useDismissedSet } from '../tools/Analysis/shared'

const NEW_CHARACTER = '__new__'

interface Props {
  book: BookData
  characters: Character[]
  busy: boolean
  onAssign: (characterId: string) => void
  onAssignNew: (name: string) => void
}

// The first-person prompt: shown when the fact ledger measured first-person
// narration and the story bible has no narrator assigned yet.
export default function NarratorCallout({ book, characters, busy, onAssign, onAssignNew }: Props) {
  const dismissed = useDismissedSet(book)
  const prompt = useMemo(() => narratorPromptState(book, dismissed), [book, dismissed])
  const [choice, setChoice] = useState<string | null>(null)
  const [newName, setNewName] = useState('')
  if (!prompt) return null
  // A pick is only honored while that character still exists, so a deleted
  // character or a book switch can never assign a dangling ID.
  const chosen = choice && (choice === NEW_CHARACTER || characters.some(c => c.id === choice)) ? choice : null
  const picked = chosen ?? prompt.character?.id ?? ''
  const ready = picked === NEW_CHARACTER ? newName.trim() !== '' : picked !== ''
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
      <select className="dialog-select" aria-label="Narrator" value={picked} onChange={e => setChoice(e.target.value)}>
        <option value="">Choose the narrator…</option>
        {characters.map(c => <option key={c.id} value={c.id}>{c.name}</option>)}
        <option value={NEW_CHARACTER}>New character…</option>
      </select>
      {picked === NEW_CHARACTER && (
        <input
          className="dialog-input chars-narrator-name"
          placeholder="Narrator's name"
          aria-label="New narrator name"
          value={newName}
          onChange={e => setNewName(e.target.value)}
        />
      )}
      <button
        className="tool-card-btn"
        disabled={busy || !ready}
        onClick={() => picked === NEW_CHARACTER ? onAssignNew(newName.trim()) : onAssign(picked)}
      >
        Set narrator
      </button>
      <button className="tool-card-btn secondary" onClick={() => dismissObservation(book, narratorPromptKey(prompt.suggested))}>
        Not now
      </button>
    </div>
  )
}
