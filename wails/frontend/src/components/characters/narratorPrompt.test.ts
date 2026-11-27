// The narrator prompt's show/hide and name-to-ID resolution contracts.

import { describe, it, expect } from 'vitest'
import { narratorPromptState, narratorPromptKey, resolveNarratorCharacter } from './narratorPrompt'
import type { BookData, Character } from '../../types/draftline'
import type { PlotwalkData } from '../../types/analysis'

function makeCharacter(overrides: Partial<Character> = {}): Character {
  return {
    id: 'c-wren',
    name: 'Wren',
    role: 'supporting',
    description: '',
    appearance: '',
    personality: '',
    motivation: '',
    notes: '',
    ...overrides,
  } as Character
}

function makeBook(plotwalk: PlotwalkData | undefined, overrides: Partial<BookData> = {}): BookData {
  return {
    version: '2.0',
    metadata: { title: 'T', author: '', publisher: '', created: '', modified: '' },
    copyright: '',
    front_matter: [],
    body: [],
    back_matter: [],
    story_bible: { characters: [makeCharacter()], plot_notes: '', timeline: '' },
    analysis: plotwalk ? { plotwalk } : {},
    ...overrides,
  } as BookData
}

const NONE: ReadonlySet<string> = new Set()

describe('resolveNarratorCharacter', () => {
  const cast = [
    makeCharacter(),
    makeCharacter({ id: 'c-quill', name: 'Quill Ashby', aliases: ['Q', 'the Quill'] }),
  ]

  it('matches the canonical name case-insensitively', () => {
    expect(resolveNarratorCharacter('wren', cast)?.id).toBe('c-wren')
  })

  it('falls back to aliases when no canonical name matches', () => {
    expect(resolveNarratorCharacter('the quill', cast)?.id).toBe('c-quill')
  })

  it('prefers a canonical match over an alias match', () => {
    const shadow = [makeCharacter({ id: 'c-a', name: 'Ivy', aliases: [] }), makeCharacter({ id: 'c-b', name: 'Fern', aliases: ['Ivy'] })]
    expect(resolveNarratorCharacter('Ivy', shadow)?.id).toBe('c-a')
  })

  it('returns null for an unknown or blank name', () => {
    expect(resolveNarratorCharacter('Nelwin', cast)).toBeNull()
    expect(resolveNarratorCharacter('  ', cast)).toBeNull()
  })
})

const firstPersonLedger = (suggested?: string): PlotwalkData => ({
  suggested_narrator: suggested,
  chapter_hashes: { 0: 'k0', 1: 'k1' },
  facts: [
    { id: 'f1', type: 'pov.first-person', chapter_index: 0 },
    { id: 'f2', type: 'pov.first-person', chapter_index: 1 },
  ],
})

describe('narratorPromptState', () => {
  it('shows with the resolved character when the engine suggests a name', () => {
    const book = makeBook(firstPersonLedger('Wren'))
    const prompt = narratorPromptState(book, NONE)
    expect(prompt?.suggested).toBe('Wren')
    expect(prompt?.character?.id).toBe('c-wren')
  })

  it('shows without a pre-fill when first-person is measured but no name agreed', () => {
    const book = makeBook(firstPersonLedger())
    const prompt = narratorPromptState(book, NONE)
    expect(prompt).not.toBeNull()
    expect(prompt?.suggested).toBe('')
    expect(prompt?.character).toBeNull()
  })

  it('stays hidden for third-person books', () => {
    expect(narratorPromptState(makeBook({ facts: [{ id: 'f1', type: 'presence.mention' }] }), NONE)).toBeNull()
    expect(narratorPromptState(makeBook(undefined), NONE)).toBeNull()
    expect(narratorPromptState(null, NONE)).toBeNull()
  })

  it('stays hidden when only a minority of chapters read first-person', () => {
    const book = makeBook({
      suggested_narrator: 'Wren',
      chapter_hashes: { 0: 'k0', 1: 'k1', 2: 'k2', 3: 'k3' },
      facts: [{ id: 'f1', type: 'pov.first-person', chapter_index: 1 }],
    })
    expect(narratorPromptState(book, NONE)).toBeNull()
  })

  it('stays hidden once a narrator is assigned', () => {
    const book = makeBook(firstPersonLedger('Wren'))
    book.story_bible!.narrator_character_id = 'c-wren'
    expect(narratorPromptState(book, NONE)).toBeNull()
  })

  it('honors a dismissal keyed to the suggested name, and resurfaces on a new suggestion', () => {
    const book = makeBook(firstPersonLedger('Wren'))
    const dismissed = new Set([narratorPromptKey('Wren')])
    expect(narratorPromptState(book, dismissed)).toBeNull()
    book.analysis!.plotwalk!.suggested_narrator = 'Quill'
    expect(narratorPromptState(book, dismissed)).not.toBeNull()
  })
})
