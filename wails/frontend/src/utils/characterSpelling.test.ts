import { describe, expect, it } from 'vitest'
import type { Character } from '../types/draftline'
import { characterSpellingNames } from './characterSpelling'

const person = (overrides: Partial<Character> = {}): Character => ({
  id: 'person', name: 'Nelwin Brindle', role: 'minor', description: '', appearance: '',
  personality: '', motivation: '', notes: '', is_auto_detected: true, detection_status: 'accepted',
  aliases: ['Nelwin Brindls', 'Nell Brindle'], spelling_aliases: ['Nell Brindle'], ...overrides,
})

describe('character spelling exceptions', () => {
  it('includes accepted names and safe aliases without suspected spellings', () => {
    expect(characterSpellingNames([person()])).toEqual(['Nelwin Brindle', 'Nell Brindle'])
  })

  it('keeps a pending candidate name but not its aliases, and drops rejected ones entirely', () => {
    expect(characterSpellingNames([
      person({ detection_status: 'review', detection_score: 1 }),
      person({ detection_status: 'rejected' }),
    ])).toEqual(['Nelwin Brindle'])
  })

  it('trusts writer-created aliases and keeps legacy automatic aliases out until re-indexing', () => {
    expect(characterSpellingNames([person({ is_auto_detected: false })]))
      .toEqual(['Nelwin Brindle', 'Nelwin Brindls', 'Nell Brindle'])
    expect(characterSpellingNames([person({ spelling_aliases: undefined })])).toEqual(['Nelwin Brindle'])
    expect(characterSpellingNames([person({ spelling_aliases: [] })])).toEqual(['Nelwin Brindle'])
  })

  it('replaces the exception list when characters are removed or names change', () => {
    expect(characterSpellingNames([])).toEqual([])
    expect(characterSpellingNames([person({ name: 'Nelwin', spelling_aliases: [] })])).toEqual(['Nelwin'])
  })
})

