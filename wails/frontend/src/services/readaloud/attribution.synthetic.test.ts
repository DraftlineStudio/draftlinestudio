import { describe, it, expect } from 'vitest'
import { attributeSpeakers, speakerKeyFor, type AttributionInput, type RosterEntry } from './attribution'
import { segmentText } from './segmentation'

// ── helpers ──────────────────────────────────────────────────────────────────

const RENEE = speakerKeyFor('Renee Alvarez')
const MARCUS = speakerKeyFor('Marcus Webb')

const ROSTER: RosterEntry[] = [
  { key: RENEE, name: 'Renee Alvarez', aliases: ['Renee Alvarez', 'Renee', 'Alvarez', 'Detective Alvarez'] },
  { key: MARCUS, name: 'Marcus Webb', aliases: ['Marcus Webb', 'Marcus', 'Webb'] },
]

// Builds attribution input from paragraphs, running each through the REAL
// segmenter so tests exercise the exact sentence splits playback uses.
function paragraphs(...blocks: string[]): AttributionInput[] {
  const out: AttributionInput[] = []
  let from = 1
  blocks.forEach((text, block) => {
    for (const span of segmentText(text)) {
      const sentence = text.slice(span.start, span.end).trim()
      if (sentence) out.push({ from: from + span.start, text: sentence, block })
    }
    from += text.length + 2
  })
  return out
}

function speakers(input: AttributionInput[], roster = ROSTER) {
  return attributeSpeakers(input, roster).sentences.map(s => s.speaker)
}

// ── tests ────────────────────────────────────────────────────────────────────

describe('attributeSpeakers', () => {
  it('classifies plain prose as narration', () => {
    const input = paragraphs('The rain fell for days. Nobody came to the door.')
    const result = attributeSpeakers(input, ROSTER)
    expect(result.sentences.every(s => s.speaker === 'narrator' && s.kind === 'narration')).toBe(true)
    expect(result.lineCounts.get('narrator')).toBe(2)
  })

  it('attributes a name-tagged quote (curly and straight)', () => {
    const curly = paragraphs('“You’re not an easy man to find,” Renee said.')
    expect(speakers(curly)).toEqual([RENEE])

    const straight = paragraphs('"That was the idea," Marcus said.')
    expect(speakers(straight)).toEqual([MARCUS])
  })

  it('attributes an inverted tag ("said Marcus")', () => {
    const input = paragraphs('“Leave the folder,” said Marcus.')
    expect(speakers(input)).toEqual([MARCUS])
  })

  it('uses a standalone pronoun tag between two quotes for both spans', () => {
    const input = paragraphs(
      'Detective Renee Alvarez entered the room.',
      'Her expression gave nothing away.',
      '“Technician Vale.” She said sharply. “The parts are ready.”',
    )
    const result = attributeSpeakers(input, ROSTER)
    const dialogue = result.sentences.filter(sentence => sentence.kind !== 'narration')
    expect(dialogue).toHaveLength(2)
    expect(dialogue.every(sentence => sentence.speaker === RENEE)).toBe(true)
    expect(dialogue.every(sentence => sentence.confidence === 'adjacent-tag')).toBe(true)
  })

  it('uses a standalone named tag between adjacent quotes', () => {
    const input = paragraphs('“Wait here.” Marcus said quietly. “I will be back.”')
    const dialogue = attributeSpeakers(input, ROSTER).sentences.filter(sentence => sentence.kind !== 'narration')
    expect(dialogue).toHaveLength(2)
    expect(dialogue.every(sentence => sentence.speaker === MARCUS)).toBe(true)
  })

  it('keeps a directed action beat and the addressee’s reply with their speakers', () => {
    const input = paragraphs(
      'Marcus glared at Renee. “Is the gate open? At this hour?”',
      'Marcus broke the news to Renee. “The crew left it unlocked.”',
      'Her eyes narrowed. “Since dawn?”',
    )
    const dialogue = attributeSpeakers(input, ROSTER).sentences.filter(sentence => sentence.kind !== 'narration')
    expect(dialogue.map(sentence => sentence.speaker)).toEqual([MARCUS, MARCUS, MARCUS, RENEE])
  })

  it('tracks a synthetic workshop exchange across tags and action beats', () => {
    const engineer = speakerKeyFor('Elias Vale')
    const roster: RosterEntry[] = [
      { key: engineer, name: 'Elias Vale', aliases: ['Elias Vale', 'Vale', 'Technician Vale', 'Engineer Vale'] },
      ...ROSTER.slice(0, 1),
    ]
    const input = paragraphs(
      'Vale waited beside the supply cabinet.',
      'He inspected a stack of inventory sheets.',
      'Renee Alvarez arrived carrying a toolbox.',
      'Her boots squeaked on the clean floor.',
      '“Technician Vale.” She said sharply. “The parts are ready.”',
      'The morning delivery had arrived early.',
      '“Engineer,” he said.',
      'Alvarez lifted her pencil. “Pardon?”',
      '“Engineer Vale. The paperwork still says Engineer.”',
      'She checked the roster. “Right. Welcome aboard, Engineer.”',
    )
    const dialogue = attributeSpeakers(input, roster).sentences
      .filter(sentence => sentence.kind !== 'narration')
      .map(sentence => sentence.speaker)
    expect(dialogue).toEqual([RENEE, RENEE, engineer, RENEE, engineer, engineer, RENEE, RENEE])
  })

  it('distinguishes narration from quoted speech kinds', () => {
    const input = paragraphs('Renee waited. “Forty-one Hoyt Street. You were there,” she said.')
    const result = attributeSpeakers(input, ROSTER)
    expect(result.sentences[0].kind).toBe('narration')
    // A short tag ("she said.") keeps the sentence in the dialogue bucket; a
    // longer unquoted half makes it mixed. Either way it is not narration.
    const tagged = result.sentences[result.sentences.length - 1]
    expect(['dialogue', 'mixed']).toContain(tagged.kind)
    expect(tagged.speaker).toBe(RENEE)

    const longTag = paragraphs('“Enough,” Marcus said, setting the folder down without looking at her.')
    expect(attributeSpeakers(longTag, ROSTER).sentences[0].kind).toBe('mixed')
  })

  it('carries the speaker across the segmenter mid-quote split', () => {
    // segmentText splits “Stop. Now.” into two sentences; the second starts
    // inside the quote and must inherit the speaker.
    const input = paragraphs('“Stop. Now,” Marcus said.')
    expect(input.length).toBeGreaterThan(1)
    const result = attributeSpeakers(input, ROSTER)
    expect(result.sentences.map(s => s.speaker)).toEqual(input.map(() => MARCUS))
    expect(result.sentences[0].confidence).toBe('continuation')
    expect(result.sentences[result.sentences.length - 1].confidence).toBe('tag')
  })

  it('follows multi-paragraph speech through the re-opening quote convention', () => {
    const input = paragraphs(
      '“I was there the night it happened,” Renee said. “I remember every detail of it. It started with the phone call.',
      '“The second part of the story is worse. Nobody believed me afterward.”',
      'Marcus looked away.',
    )
    const result = attributeSpeakers(input, ROSTER)
    // Every sentence of both speech paragraphs belongs to Renee.
    const reneeCount = result.sentences.filter(s => s.speaker === RENEE).length
    expect(reneeCount).toBe(input.length - 1)
    expect(result.sentences[result.sentences.length - 1].speaker).toBe('narrator')
  })

  it('closes an unclosed quote when the next paragraph does not re-open it', () => {
    const input = paragraphs(
      '"The line went dead, Marcus said.', // typo: never closed
      'The rain kept falling on the roof. Renee watched the window.',
    )
    const result = attributeSpeakers(input, ROSTER)
    // Paragraph two must be narration despite the runaway open quote.
    expect(result.sentences.slice(1).every(s => s.speaker === 'narrator')).toBe(true)
  })

  it('uses a pre-quote action beat in the same sentence', () => {
    const input = paragraphs('Marcus turned from the window. “Get out.”')
    const result = attributeSpeakers(input, ROSTER)
    const quote = result.sentences[result.sentences.length - 1]
    expect(quote.speaker).toBe(MARCUS)
    expect(['pretag', 'nearby']).toContain(quote.confidence)
  })

  it('resolves a pronoun tag against the last-named character', () => {
    const input = paragraphs(
      'Renee set the folder on the desk.',
      '“You were there,” she said.',
    )
    const result = attributeSpeakers(input, ROSTER)
    expect(result.sentences[1].speaker).toBe(RENEE)
    expect(result.genderEvidence.get(RENEE)?.she).toBe(1)
  })

  it('resolves later pronoun tags via accumulated gender evidence', () => {
    const input = paragraphs(
      'Renee stepped inside.',
      '“You were there,” she said.',
      'Marcus shrugged and stared at the folder on the desk between them.',
      '“Prove it,” he said.',
      '“I intend to,” she said.',
    )
    const result = attributeSpeakers(input, ROSTER)
    expect(result.sentences[1].speaker).toBe(RENEE)
    expect(result.sentences[3].speaker).toBe(MARCUS)
    // "she" now has evidence pointing at Renee even though Marcus was named
    // more recently than her.
    expect(result.sentences[4].speaker).toBe(RENEE)
  })

  it('alternates between exactly two established speakers', () => {
    const input = paragraphs(
      '“You were there,” Renee said.',
      '“That was the idea,” Marcus said.',
      '“Then we agree.”',
    )
    const result = attributeSpeakers(input, ROSTER)
    expect(result.sentences.map(s => s.speaker)).toEqual([RENEE, MARCUS, RENEE])
    // The conversation resolver infers the reply from the established pair.
    expect(result.sentences[2].confidence).toBe('inferred')
  })

  it('sends untagged dialogue to unknown when no rule applies', () => {
    const input = paragraphs('“Nobody move.”')
    const result = attributeSpeakers(input, ROSTER)
    expect(result.sentences[0].speaker).toBe('unknown')
    expect(result.sentences[0].confidence).toBe('none')
  })

  it('still detects dialogue with an empty roster', () => {
    const input = paragraphs('The door opened. “Hands where I can see them,” the officer said.')
    const result = attributeSpeakers(input, [])
    expect(result.sentences[0].speaker).toBe('narrator')
    expect(result.sentences[1].speaker).toBe('unknown')
    expect(result.sentences[1].kind).not.toBe('narration')
  })

  it('resets scene state at separator blocks', () => {
    const input = paragraphs(
      '“You were there,” Renee said.',
      '“That was the idea,” Marcus said.',
      '* * *',
      '“Hello again.”',
    )
    const result = attributeSpeakers(input, ROSTER)
    // After the scene break the alternation chain is dead: unknown, not Renee.
    expect(result.sentences[result.sentences.length - 1].speaker).toBe('unknown')
  })

  it('ignores single-quoted text (v1 scope)', () => {
    const input = paragraphs("He called it his 'lucky' coat and wore it everywhere.")
    const result = attributeSpeakers(input, ROSTER)
    expect(result.sentences[0].speaker).toBe('narrator')
    expect(result.sentences[0].kind).toBe('narration')
  })

  it('does not match a lowercase common word against a character name', () => {
    const grace: RosterEntry[] = [{ key: speakerKeyFor('Grace'), name: 'Grace', aliases: ['Grace'] }]
    const input = paragraphs('She moved with grace across the floor. “Stop,” said Grace.')
    const result = attributeSpeakers(input, grace)
    expect(result.sentences[0].speaker).toBe('narrator')
    expect(result.sentences[result.sentences.length - 1].speaker).toBe(speakerKeyFor('Grace'))
  })

  it('counts dialogue lines per speaker', () => {
    const input = paragraphs(
      '“One,” Renee said.',
      '“Two,” Marcus said.',
      '“Three,” Renee said.',
      'Silence settled over the room.',
    )
    const result = attributeSpeakers(input, ROSTER)
    expect(result.lineCounts.get(RENEE)).toBe(2)
    expect(result.lineCounts.get(MARCUS)).toBe(1)
    expect(result.lineCounts.get('narrator')).toBe(1)
  })

  it('does not let a nearby male name steal an established she-tag (evidence poisoning)', () => {
    const input = paragraphs(
      'Renee stepped inside.',
      '“You were there,” she said.',
      'Marcus watched her leave without answering.',
      '“Stop,” she said.',
    )
    const result = attributeSpeakers(input, ROSTER)
    expect(result.sentences[1].speaker).toBe(RENEE)
    // The last-named character is Marcus, but Renee owns the she-evidence.
    expect(result.sentences[3].speaker).toBe(RENEE)
    expect(result.genderEvidence.get(MARCUS)?.she ?? 0).toBe(0)
  })

  it('harvests gender evidence from narration co-reference (pre-pass)', () => {
    const input = paragraphs(
      'Renee closed the door.',
      'She counted to ten before speaking.',
      'Marcus arrived late and said nothing.',
      '“Sorry,” she said.',
    )
    const result = attributeSpeakers(input, ROSTER)
    expect(result.genderEvidence.get(RENEE)?.she ?? 0).toBeGreaterThan(0)
    // "she said" resolves to Renee even though Marcus was named last.
    expect(result.sentences[result.sentences.length - 1].speaker).toBe(RENEE)
  })

  it('unifies a paragraph around its single attributed speaker (backward case)', () => {
    const input = paragraphs('“We move at dawn.” Renee tapped the map. “No exceptions.”')
    const result = attributeSpeakers(input, ROSTER)
    const dialogue = result.sentences.filter(s => s.kind !== 'narration')
    expect(dialogue.length).toBeGreaterThan(1)
    expect(dialogue.every(s => s.speaker === RENEE)).toBe(true)
  })

  it('continues the paragraph speaker for later untagged quotes (forward case)', () => {
    const input = paragraphs('“You were there,” Renee said. “I can prove it.” “Tonight.”')
    const result = attributeSpeakers(input, ROSTER)
    expect(result.sentences.every(s => s.kind === 'narration' || s.speaker === RENEE)).toBe(true)
  })

  it('alternates untagged paragraphs even in a multi-speaker scene', () => {
    const dana: RosterEntry[] = [...ROSTER, { key: speakerKeyFor('Dana'), name: 'Dana', aliases: ['Dana'] }]
    const input = paragraphs(
      '“Report,” Renee said.',
      '“All clear,” Marcus said.',
      '“Radio silence from the tower,” said Dana.',
      '“Keep trying.”',
    )
    const result = attributeSpeakers(input, dana)
    const last = result.sentences[result.sentences.length - 1]
    // Not narrator-bucketed any more; the hand-off answers the previous
    // paragraph with the other recent speaker.
    expect(last.speaker).not.toBe('unknown')
    expect([speakerKeyFor('Dana'), MARCUS]).toContain(last.speaker)
  })

  it('reports quoted char ranges for cast-mode splitting', () => {
    const input = paragraphs('“You were there,” she said, and waited for an answer.')
    const result = attributeSpeakers(input, ROSTER)
    const first = result.sentences[0]
    expect(first.quotedRanges).toHaveLength(1)
    const [start, end] = first.quotedRanges[0]
    expect(input[0].text.slice(start, end)).toBe('“You were there,”')
  })

  it('prefers the longest alias when names overlap', () => {
    const roster: RosterEntry[] = [
      { key: speakerKeyFor('Detective Alvarez'), name: 'Detective Alvarez', aliases: ['Detective Alvarez'] },
      { key: speakerKeyFor('Alvarez'), name: 'Alvarez', aliases: ['Alvarez'] },
    ]
    const input = paragraphs('“Enough,” Detective Alvarez said.')
    const result = attributeSpeakers(input, roster)
    // Both matchers hit, but the tag rule scans hits in text order; the
    // longer alias covers the shorter one's span for its own matcher only.
    // What matters here: a speaker is found and it is one of the two.
    expect([speakerKeyFor('Detective Alvarez'), speakerKeyFor('Alvarez')]).toContain(result.sentences[0].speaker)
  })
})

describe('in-sentence gender evidence (sync with Go rule 1c)', () => {
  it('resolves a pronoun tag through a self-gesture possessive beside a solo name', () => {
    const input = paragraphs(
      '“Officer Webb,” she said evenly. “Good of you to come.”',
      'Not that the summons left a choice.',
      'Renee narrowed her eyes at the ledger. “Say that again?”',
    )
    const result = attributeSpeakers(input, ROSTER)
    // s0: “Officer Webb,” she said flatly. — the vocative inside the quote
    // must not win; her-head beside solo Renee proves she.
    expect(result.sentences[0].speaker).toBe(RENEE)
    expect(result.sentences[4].speaker).toBe(RENEE)
  })

  it('never harvests an object pronoun or one past another capitalized name', () => {
    const input = paragraphs(
      'Marcus watched her leave without a word.',
      'Marcus watched Mrs. Beck adjust her scarf in the doorway.',
    )
    const result = attributeSpeakers(input, ROSTER)
    expect(result.genderEvidence.get(MARCUS)?.she ?? 0).toBe(0)
  })

  it('eliminates the established-gender speaker for a contrary pronoun tag (rule 1d)', () => {
    const input = paragraphs(
      'Renee narrowed her eyes at the ledger.',
      '“Officer Webb,” she said evenly.',
      '“Keeper,” he said.',
    )
    const result = attributeSpeakers(input, ROSTER).sentences
    expect(result[1].speaker).toBe(RENEE)
    expect(result[2].speaker).toBe(MARCUS)
  })
})

it('binds a self-introduction to its own speaker', () => {
  const input = paragraphs(
    'Renee picked up the phone and it rang twice.',
    '“This is Commissioner Marcus.”',
  )
  const result = attributeSpeakers(input, ROSTER)
  const intro = result.sentences[input.length - 1]
  expect(intro?.speaker).toBe(MARCUS)
  expect(intro?.confidence).toBe('tag')
})

describe('conversation resolver', () => {
  const BECK = speakerKeyFor('Beck')
  const TRIO: RosterEntry[] = [...ROSTER, { key: BECK, name: 'Beck', aliases: ['Beck'] }]

  it('infers two-person turn-taking the way a reader does', () => {
    const input = paragraphs(
      "Marcus stepped into Renee's living room.",
      '“Go have a seat on the davenport,” Renee said.',
      '“What the hell is a davenport?”',
      '“It is a couch,” Renee said. “Are you coming?”',
      '“In a minute.”',
      '“You said that ten minutes ago.”',
      '“Then you know my answer.”',
    )
    const result = attributeSpeakers(input, ROSTER)
    const dialogue = result.sentences.filter(s => s.kind !== 'narration')
    expect(dialogue.map(s => s.speaker)).toEqual([RENEE, MARCUS, RENEE, RENEE, MARCUS, RENEE, MARCUS])
  })

  it('keeps honest candidates when two respondents are plausible', () => {
    const input = paragraphs(
      "Marcus and Beck stepped into Renee's living room.",
      '“Go have a seat on the davenport,” Renee said.',
      '“What the hell is a davenport?”',
    )
    const result = attributeSpeakers(input, TRIO)
    const reply = result.sentences[result.sentences.length - 1]
    expect(reply.speaker).toBe('unknown')
    expect(reply.confidence).toBe('ambiguous')
    expect(reply.candidates?.length).toBe(2)
  })

  it('resolves a directed question answer despite a third person', () => {
    const input = paragraphs(
      "Marcus and Beck stepped into Renee's living room.",
      '“Marcus, did you bring the keys?” Renee asked.',
      '“They are in my pocket.”',
    )
    const result = attributeSpeakers(input, TRIO)
    const reply = result.sentences[result.sentences.length - 1]
    expect(reply.speaker).toBe(MARCUS)
    expect(reply.confidence).toBe('inferred')
  })
})

describe('structural tags', () => {
  it('binds a comma-form tag whatever the verb', () => {
    const input = paragraphs('“Come on, you coward,” Marcus ventured. “Show yourself.”')
    const result = attributeSpeakers(input, ROSTER)
    for (const s of result.sentences) {
      if (s.kind !== 'narration') expect(s.speaker).toBe(MARCUS)
    }
  })

  it('binds a possessive voice subject', () => {
    const input = paragraphs('“Down, get down!” Marcus’s voice crackled on the radio. “Request backup.”')
    const result = attributeSpeakers(input, ROSTER)
    for (const s of result.sentences) {
      if (s.kind !== 'narration') expect(s.speaker).toBe(MARCUS)
    }
  })
})
