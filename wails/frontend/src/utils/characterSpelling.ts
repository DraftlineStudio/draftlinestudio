import type { Character } from '../types/draftline'
import { isConfirmedCharacter } from './characterStatus'

// Spelling exemptions are recall-first where the rest of the app is
// precision-first: red-underlining a real name costs the writer more than
// missing a typo, so every detected entity's name counts the moment the
// detector lists it — a pub, a street, a surname — and rejecting the
// candidate is what restores flagging. Aliases stay confirmation-gated:
// automatic alias lists are where suspected misspellings live.
export function characterSpellingNames(characters: Character[]): string[] {
  return characters.flatMap(character => {
    if (character.is_auto_detected && character.detection_status === 'rejected') return []
    if (!isConfirmedCharacter(character)) return [character.name]
    return [
      character.name,
      ...(character.is_auto_detected ? character.spelling_aliases ?? [] : character.aliases ?? []),
    ]
  })
}
