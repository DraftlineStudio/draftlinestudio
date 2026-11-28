// Structural dialogue-tag recognition, the Read Aloud twin of the Go module
// (internal/dialogue/structural.go). Tags are recognized by sentence syntax,
// not verb vocabulary.

import type { Matcher, Pronoun, SpeakerKey } from './attribution'
import { findRosterHits } from './attribution'

// Structural tag recognition (sync with Go structuralTagSpeaker): a quote
// closing on a comma followed by a leading name and a predicate is a tag
// whatever the verb, and a possessive voice subject is an utterance by
// grammar — a voice can only speak.
const COMMA_CLOSE = /,\s*[”"']$/
const PREDICATE_AFTER = /^\s+\p{Ll}/u
export const VOICE_SUBJECT = /^[’']s\s+voice\b/
const PRONOUN_PREDICATE = /^(he|she|they)\s+\p{Ll}/u

export function structuralTagSpeaker(
  text: string,
  quotedRanges: Array<[number, number]>,
  matchers: Matcher[],
): SpeakerKey | null {
  for (const [start, end] of quotedRanges) {
    if (start < 0 || end > text.length || end <= start) continue
    const quoted = text.slice(start, end)
    const after = text.slice(end).replace(/^[ \t]+/, '')
    const hits = findRosterHits(after, matchers)
    if (hits.length === 0 || hits[0].index !== 0) continue
    const rest = after.slice(hits[0].length)
    if (VOICE_SUBJECT.test(rest)) return hits[0].key
    if (COMMA_CLOSE.test(quoted) && PREDICATE_AFTER.test(rest)) return hits[0].key
  }
  // Inverted comma-form: "…," ventured Varga.
  for (const [start, end] of quotedRanges) {
    if (start < 0 || end > text.length || end <= start) continue
    if (!COMMA_CLOSE.test(text.slice(start, end))) continue
    const after = text.slice(end).replace(/^[ \t]+/, '')
    const m = INVERTED_LEAD.exec(after)
    if (!m) continue
    const hits = findRosterHits(after.slice(m[0].length), matchers)
    if (hits.length > 0 && hits[0].index === 0) return hits[0].key
  }
  return null
}

const INVERTED_LEAD = /^\p{Ll}[\w'\u2019]*\s+/u

export function structuralPronounTag(text: string, quotedRanges: Array<[number, number]>): Pronoun | null {
  for (const [start, end] of quotedRanges) {
    if (start < 0 || end > text.length || end <= start) continue
    if (!COMMA_CLOSE.test(text.slice(start, end))) continue
    const after = text.slice(end).replace(/^[ \t]+/, '')
    const m = PRONOUN_PREDICATE.exec(after)
    if (m) return m[1] as Pronoun
  }
  return null
}
