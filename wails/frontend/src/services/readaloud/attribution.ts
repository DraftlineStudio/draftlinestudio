// Per-sentence speaker attribution for Read Aloud cast mode. Pure module —
import { applyTrail } from './trail'
// no store imports, no editor types — so it unit-tests like segmentation.ts.
//
// Input is the full chapter's sentences (collectSentences output: text plus
// paragraph/block index); output attributes each sentence to the narrator, a
// roster character, or the unknown bucket. Everything is deterministic and
// local: quote-span tracking plus dialogue-tag/mention heuristics, no AI.
//
// Two phases:
//   A) a quote-span state machine that survives the segmenter's mid-quote
//      sentence splits ("Stop. Now." is two sentences) and multi-paragraph
//      speech (unclosed quote + next paragraph re-opening with a quote char);
//   B) per-sentence attribution rules, first hit wins: same-sentence tag,
//      pre-quote tag/action beat, quote continuation, nearby mention,
//      two-speaker alternation, unknown.
//
// Deliberate v1 scope limits (documented in docs/frontend/READ-ALOUD.md):
// em-dash and single-quote dialogue read as narration; a "mixed" sentence
// (quote + tag) is spoken whole in the character's voice; untagged
// three-plus-party exchanges land in the unknown bucket.

export type SpeakerKey = 'narrator' | 'unknown' | `char:${string}`

export interface RosterEntry {
  key: SpeakerKey // 'char:<lowercased canonical name>'
  name: string // canonical display name
  aliases: string[] // includes the name itself; matched longest-first
}

export type SentenceKind = 'narration' | 'dialogue' | 'mixed'
export type Confidence = 'tag' | 'adjacent-tag' | 'pretag' | 'trail' | 'continuation' | 'nearby' | 'alternation' | 'none'

export interface AttributedSentence {
  from: number // join key back to DocSentence.from
  speaker: SpeakerKey
  kind: SentenceKind
  confidence: Confidence
  // Quoted-speech char ranges (quote marks included) — cast mode splits the
  // sentence along these so narration asides stay in the narrator's voice.
  quotedRanges: Array<[number, number]>
}

export interface GenderEvidence {
  he: number
  she: number
  they: number
}

export interface AttributionResult {
  sentences: AttributedSentence[]
  // Dialogue+mixed sentence counts per speaker; the narrator's entry counts
  // narration sentences instead.
  lineCounts: Map<SpeakerKey, number>
  // Pronoun evidence accumulated from resolved "he said"-style tags.
  genderEvidence: Map<SpeakerKey, GenderEvidence>
}

export interface AttributionInput {
  from: number
  text: string
  block?: number
}

// Verbs that mark a dialogue tag ("...," she said). Lowercase; matched
// case-insensitively against the token next to a name or pronoun.
const TAG_VERBS = new Set([
  'said', 'asked', 'replied', 'whispered', 'shouted', 'muttered', 'murmured',
  'cried', 'called', 'answered', 'added', 'continued', 'snapped', 'hissed',
  'growled', 'breathed', 'began', 'insisted', 'admitted', 'agreed',
  'demanded', 'offered', 'warned', 'told', 'repeated', 'echoed', 'managed',
  'pressed', 'countered', 'blurted', 'stammered', 'sighed', 'laughed',
])

type Pronoun = 'he' | 'she' | 'they'

// A sentence at most this many unquoted non-space characters is pure
// dialogue; more unquoted text makes it "mixed" (quote plus tag/narration).
const MIXED_UNQUOTED_CHARS = 15

const OPENERS: Record<string, string> = { '“': '”', '«': '»', '"': '"' }

// A textblock containing only separator glyphs is a scene break.
export const SCENE_SEPARATOR = /^[\s*\-–—~•#_.]+$/

function isStraightQuoteOpener(prev: string | null): boolean {
  return prev === null || /[\s([—–-]/.test(prev)
}

// ── Phase A: quote spans ─────────────────────────────────────────────────────

interface QuoteScan {
  kind: SentenceKind
  startsInsideQuote: boolean
  quoteOpensHere: boolean
  // Id of the quote span this sentence's speech belongs to (open → close,
  // including paragraph continuations); null for pure narration. A tag found
  // anywhere in a span names every sentence of it.
  spanId: number | null
  // Char ranges of quoted speech within the sentence (quote marks included).
  quotedRanges: Array<[number, number]>
  // Unquoted stretches of the sentence text (for tag matching), and the
  // unquoted prefix before the first quote (for pre-quote tag matching).
  unquoted: string
  unquotedBeforeQuote: string
}

function scanQuotes(sentences: AttributionInput[]): QuoteScan[] {
  const scans: QuoteScan[] = []
  let inQuote = false
  let closer = ''
  let nextSpanId = 0
  let activeSpanId = -1
  let prevBlock: number | undefined

  for (const sentence of sentences) {
    const text = sentence.text
    let index = 0
    let quoteStartIdx = 0 // range start when the sentence begins inside a quote

    if (sentence.block !== prevBlock && prevBlock !== undefined && inQuote) {
      // Convention: a speech spanning paragraphs leaves its quote unclosed
      // and re-opens with a quote char at the next paragraph start. If the
      // new paragraph does NOT re-open, the quote is over (or was a typo) —
      // close it so an unclosed straight quote can't swallow the chapter.
      const first = text.trimStart()[0] ?? ''
      if (OPENERS[first] && OPENERS[first] === closer) {
        // Continuation: consume the re-opening char as a marker, stay inside.
        quoteStartIdx = text.indexOf(first)
        index = quoteStartIdx + 1
      } else {
        inQuote = false
        closer = ''
      }
    }
    prevBlock = sentence.block

    const startsInsideQuote = inQuote
    let spanId: number | null = startsInsideQuote ? activeSpanId : null
    let quoteOpensHere = false
    let quoted = 0
    // Char ranges of quoted speech within this sentence (quote marks
    // included) — the seams the cast-mode unit splitter cuts along.
    const quotedRanges: Array<[number, number]> = []
    const unquotedParts: string[] = []
    let current = ''
    let beforeQuote: string | null = null

    for (; index < text.length; index++) {
      const ch = text[index]
      if (!inQuote) {
        const isOpener = ch === '“' || ch === '«'
          || (ch === '"' && isStraightQuoteOpener(index === 0 ? null : text[index - 1]))
        if (isOpener) {
          inQuote = true
          closer = OPENERS[ch]
          quoteOpensHere = true
          quoteStartIdx = index
          activeSpanId = nextSpanId++
          if (spanId === null) spanId = activeSpanId
          if (beforeQuote === null) beforeQuote = current
          if (current.trim()) unquotedParts.push(current)
          current = ''
          continue
        }
        current += ch
      } else {
        if (ch === closer) {
          inQuote = false
          closer = ''
          quotedRanges.push([quoteStartIdx, index + 1])
          continue
        }
        quoted++
      }
    }
    if (current.trim()) unquotedParts.push(current)
    if (inQuote) quotedRanges.push([quoteStartIdx, text.length])

    const unquoted = unquotedParts.join(' ')
    const unquotedDense = unquoted.replace(/\s/g, '').length
    const kind: SentenceKind = quoted === 0 && !startsInsideQuote && !quoteOpensHere
      ? 'narration'
      : unquotedDense <= MIXED_UNQUOTED_CHARS ? 'dialogue' : 'mixed'

    scans.push({
      kind,
      startsInsideQuote,
      quoteOpensHere,
      spanId: kind === 'narration' ? null : spanId,
      quotedRanges,
      unquoted,
      unquotedBeforeQuote: beforeQuote ?? '',
    })
  }
  return scans
}

// ── Roster matching ──────────────────────────────────────────────────────────

interface Matcher {
  key: SpeakerKey
  patterns: RegExp[]
}

function escapeRegExp(text: string): string {
  return text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
}

function buildMatchers(roster: RosterEntry[]): Matcher[] {
  return roster.map(entry => ({
    key: entry.key,
    patterns: [...new Set([entry.name, ...entry.aliases])]
      .filter(alias => alias.trim().length > 1)
      .sort((a, b) => b.length - a.length)
      // Case-sensitive as written: "Grace" the character must not match
      // "grace" the noun.
      .map(alias => new RegExp(`(^|\\W)(${escapeRegExp(alias)})(?=\\W|$)`, 'g')),
  }))
}

interface RosterHit {
  key: SpeakerKey
  index: number
  length: number
}

// The name span of a self-introduction at a quote's opening
// ("This is President Mercer.", "It's Varga.").
const SELF_INTRO = /[\u201C"']\s*(?:This is|It[\u2019']s|It is)\s+([^."\u201D,!?]{2,50})/

// Stronger tiers first, mirroring the Go attributor's tierRank.
const TIER_RANK: Record<string, number> = {
  tag: 7, 'adjacent-tag': 6, pretag: 5, trail: 4, nearby: 3,
  continuation: 2, alternation: 1, none: 0,
}

function findRosterHits(text: string, matchers: Matcher[]): RosterHit[] {
  const hits: RosterHit[] = []
  for (const matcher of matchers) {
    for (const pattern of matcher.patterns) {
      pattern.lastIndex = 0
      let match: RegExpExecArray | null
      while ((match = pattern.exec(text)) !== null) {
        const index = match.index + match[1].length
        // Longest-alias-first within a matcher: skip shorter aliases that
        // land inside an already-recorded hit for the same character.
        if (!hits.some(h => h.key === matcher.key && index >= h.index && index < h.index + h.length)) {
          hits.push({ key: matcher.key, index, length: match[2].length })
        }
      }
    }
  }
  return hits.sort((a, b) => a.index - b.index)
}

// ── Phase B: attribution ─────────────────────────────────────────────────────

function emptyEvidence(): GenderEvidence {
  return { he: 0, she: 0, they: 0 }
}

// Positive support: the pronoun has been observed for this character and is
// their majority pronoun. (Empty evidence is NOT support — guessing "she" at
// whoever was last named is how a male character ends up remembered as
// "she" and cast in the wrong voice.)
function evidenceSupports(evidence: GenderEvidence | undefined, pronoun: Pronoun): boolean {
  if (!evidence) return false
  const count = evidence[pronoun]
  // Strict majority: tied evidence supports nobody, so a cross-gender
  // contact sentence can never flip a binding.
  for (const other of ['he', 'she', 'they'] as const) {
    if (other !== pronoun && evidence[other] >= count) return false
  }
  return count > 0
}

// Nouns a possessive pronoun beside a solo name refers to the name's own
// body with ("tilted her head"); contact shapes like "shook her hand" stay
// out because the hand is usually someone else's.
const SELF_GESTURE_NOUNS = new Set([
  'head', 'eyes', 'eye', 'brow', 'brows', 'jaw', 'lips', 'lip', 'throat',
  'breath', 'voice', 'gaze', 'chin', 'nose', 'tongue', 'teeth', 'temples',
  'shoulders',
])

// A self-referential pronoun after a solo name in the same narration
// sentence — a reflexive, or his/her followed by a self-gesture noun —
// stopping at any other capitalized word so a bystander's pronoun never
// counts.
// Remembered dialogue ("Ruiz had said", a beat opening "Ruiz had just
// shrugged") keeps its speaker for playback but stays out of the live
// conversation's turn-taking state. Kept in sync with the Go cascade.
const PAST_TAG_RE = /\b(?:had|would)\s+(?:just\s+)?(?:said|says|asked|told|replied|answered|whispered|muttered|shouted|called|added|warned|promised)\b/i

const ANCHOR_PLUPERFECT_RE = /^\W*\p{Lu}[\w'’]*(?:\s+\p{Lu}[\w'’]*)?\s+(?:had|would)\b/u

function inSentencePronoun(text: string, after: number): Pronoun | null {
  const clean = (field: string) => {
    let word = field.replace(/^[.,;:!?"'’”—–()]+|[.,;:!?"'’”—–()]+$/g, '')
    const cut = word.search(/['’]/)
    if (cut > 0) word = word.slice(0, cut)
    return word
  }
  const fields = text.slice(after).split(/\s+/)
  for (let i = 0; i < fields.length; i++) {
    const word = clean(fields[i])
    if (!word) continue
    if (/^\p{Lu}/u.test(word)) return null
    const lower = word.toLowerCase()
    if (lower === 'himself') return 'he'
    if (lower === 'herself') return 'she'
    if ((lower === 'his' || lower === 'her') && i + 1 < fields.length
      && SELF_GESTURE_NOUNS.has(clean(fields[i + 1]).toLowerCase())) {
      return lower === 'his' ? 'he' : 'she'
    }
  }
  return null
}

function evidenceEmpty(evidence: GenderEvidence | undefined): boolean {
  return !evidence || evidence.he + evidence.she + evidence.they === 0
}

// Finds "<Name> said" / "said <Name>" in unquoted text; returns the speaker.
function findNamedTag(unquoted: string, matchers: Matcher[]): SpeakerKey | null {
  const hits = findRosterHits(unquoted, matchers)
  for (const hit of hits) {
    const after = unquoted.slice(hit.index + hit.length).match(/^\s*,?\s*(?:had\s+|would\s+)?([A-Za-z']+)/)
    if (after && TAG_VERBS.has(after[1].toLowerCase())) return hit.key
    const before = unquoted.slice(0, hit.index).match(/([A-Za-z']+)\s*$/)
    if (before && TAG_VERBS.has(before[1].toLowerCase())) return hit.key
  }
  return null
}

function findPronounTag(unquoted: string): Pronoun | null {
  const match = /(^|\W)(he|she|they)\s+(?:had\s+|would\s+)?([A-Za-z']+)/i.exec(unquoted)
  if (match && TAG_VERBS.has(match[3].toLowerCase())) return match[2].toLowerCase() as Pronoun
  return null
}

function findLeadingPronoun(text: string): Pronoun | null {
  const match = /^(he|she|they)\b/i.exec(text.trim())
  return match ? match[1].toLowerCase() as Pronoun : null
}

export function attributeSpeakers(
  sentences: AttributionInput[],
  roster: RosterEntry[],
): AttributionResult {
  const scans = scanQuotes(sentences)
  const matchers = buildMatchers(roster)

  const out: AttributedSentence[] = []
  const lineCounts = new Map<SpeakerKey, number>()
  const genderEvidence = new Map<SpeakerKey, GenderEvidence>()

  // Scene-scoped context; reset at separator blocks.
  let lastSpeaker: SpeakerKey | null = null
  let prevParaSpeaker: SpeakerKey | null = null // last CHARACTER dialogue speaker of the previous paragraph
  let paraCharSpeaker: SpeakerKey | null = null // last character dialogue speaker within THIS paragraph
  let recentSpeakers: SpeakerKey[] = [] // last two DISTINCT dialogue speakers, most recent first
  let lastNamedInNarration: { key: SpeakerKey; block: number | undefined } | null = null
  let sceneSpeakers = new Set<SpeakerKey>()

  let prevMemory = false
  let prevMemoryBlock: number | undefined

  const resetScene = () => {
    lastSpeaker = null
    prevMemory = false
    prevMemoryBlock = undefined
    prevParaSpeaker = null
    paraCharSpeaker = null
    recentSpeakers = []
    lastNamedInNarration = null
    sceneSpeakers = new Set()
  }

  const bumpEvidence = (key: SpeakerKey, pronoun: Pronoun) => {
    const evidence = genderEvidence.get(key) ?? emptyEvidence()
    evidence[pronoun]++
    genderEvidence.set(key, evidence)
  }

  // Pre-pass: harvest gender evidence from narration co-reference — a solo
  // character mention followed (within a paragraph) by a He/She/They-initial
  // narration sentence. Gives pronoun tags something solid to resolve
  // against from the first page, so an early wrong guess can't poison the
  // ledger and flip a character's voice mid-chapter.
  {
    let solo: { key: SpeakerKey; block: number | undefined } | null = null
    for (let i = 0; i < sentences.length; i++) {
      const sentence = sentences[i]
      if (SCENE_SEPARATOR.test(sentence.text)) {
        solo = null
        continue
      }
      if (scans[i].kind !== 'narration') continue
      const lead = /^(He|She|They)\b/.exec(sentence.text.trim())
      if (lead && solo
        && (sentence.block === undefined || solo.block === undefined || sentence.block - solo.block <= 1)) {
        bumpEvidence(solo.key, lead[1].toLowerCase() as Pronoun)
      }
      const hits = findRosterHits(sentence.text, matchers)
      if (hits.length === 1) {
        solo = { key: hits[0].key, block: sentence.block }
        const pronoun = inSentencePronoun(sentence.text, hits[0].index + hits[0].length)
        if (pronoun) bumpEvidence(hits[0].key, pronoun)
      } else if (hits.length > 1) solo = null
    }
  }

  // A dialogue tag is often its own segmented sentence between quotations:
  // Treat that narration sentence as an attribution anchor for adjacent spans in
  // the same paragraph. The tag itself remains narration and keeps the
  // narrator voice.
  const adjacentSpanSpeakers = new Map<number, SpeakerKey>()
  const adjacentSpanMemory = new Set<number>()
  const conflictedSpans = new Set<number>()
  const anchorSpan = (spanId: number | null, speaker: SpeakerKey) => {
    if (spanId === null || conflictedSpans.has(spanId)) return
    const existing = adjacentSpanSpeakers.get(spanId)
    if (existing && existing !== speaker) {
      adjacentSpanSpeakers.delete(spanId)
      conflictedSpans.add(spanId)
      return
    }
    adjacentSpanSpeakers.set(spanId, speaker)
  }
  const resolveStandalonePronoun = (index: number, pronoun: Pronoun): SpeakerKey | null => {
    let nearestWithoutEvidence: SpeakerKey | null = null
    const block = sentences[index].block
    for (let j = index - 1; j >= 0; j--) {
      const candidateBlock = sentences[j].block
      if (block !== undefined && candidateBlock !== undefined && block - candidateBlock > 3) break
      if (scans[j].kind !== 'narration') continue
      const hits = findRosterHits(sentences[j].text, matchers)
      for (let h = hits.length - 1; h >= 0; h--) {
        const key = hits[h].key
        const evidence = genderEvidence.get(key)
        if (evidenceSupports(evidence, pronoun)) return key
        if (!nearestWithoutEvidence && evidenceEmpty(evidence)) nearestWithoutEvidence = key
      }
    }
    const supported = [...genderEvidence.entries()]
      .filter(([, evidence]) => evidenceSupports(evidence, pronoun))
      .sort((a, b) => b[1][pronoun] - a[1][pronoun])
    if (supported.length === 1 || (supported.length > 1 && supported[0][1][pronoun] > supported[1][1][pronoun])) {
      return supported[0][0]
    }
    return nearestWithoutEvidence
  }
  for (let i = 0; i < sentences.length; i++) {
    if (scans[i].kind !== 'narration') continue
    const sameBlock = (index: number) => index >= 0 && index < sentences.length
      && sentences[index].block === sentences[i].block
    const previous = sameBlock(i - 1) && scans[i - 1].kind !== 'narration' ? scans[i - 1].spanId : null
    const next = sameBlock(i + 1) && scans[i + 1].kind !== 'narration' ? scans[i + 1].spanId : null
    if (previous === null && next === null) continue

    let speaker = findNamedTag(sentences[i].text, matchers)
    const pronoun = speaker ? null : findPronounTag(sentences[i].text)
    if (!speaker && pronoun) speaker = resolveStandalonePronoun(i, pronoun)
    if (!speaker) continue
    anchorSpan(previous, speaker)
    anchorSpan(next, speaker)
    if (PAST_TAG_RE.test(sentences[i].text)) {
      // "Walk away." Marsh had said that twice. — the anchored quote is
      // remembered speech, not a live turn (sync with Go).
      if (previous !== null && previous >= 0) adjacentSpanMemory.add(previous)
      if (next !== null && next >= 0) adjacentSpanMemory.add(next)
    }
    if (pronoun) bumpEvidence(speaker, pronoun)
  }

  let prevBlock: number | undefined

  for (let i = 0; i < sentences.length; i++) {
    const sentence = sentences[i]
    const scan = scans[i]
    const newParagraph = sentence.block !== prevBlock

    if (newParagraph) {
      prevParaSpeaker = paraCharSpeaker ?? prevParaSpeaker
      paraCharSpeaker = null
    }
    prevBlock = sentence.block

    if (SCENE_SEPARATOR.test(sentence.text)) {
      resetScene()
      out.push({ from: sentence.from, speaker: 'narrator', kind: 'narration', confidence: 'none', quotedRanges: [] })
      continue
    }

    if (scan.kind === 'narration') {
      const hits = findRosterHits(sentence.text, matchers)
      if (hits.length) lastNamedInNarration = { key: hits[hits.length - 1].key, block: sentence.block }
      out.push({ from: sentence.from, speaker: 'narrator', kind: 'narration', confidence: 'none', quotedRanges: [] })
      continue
    }

    // Dialogue or mixed — rules in order, first hit wins.
    let speaker: SpeakerKey | null = null
    let confidence: Confidence = 'none'
    const pronoun = findPronounTag(scan.unquoted)

    // 0. A standalone narration tag immediately beside this quote is more
    // explicit than all continuity and alternation guesses below.
    if (scan.spanId !== null) {
      const adjacent = adjacentSpanSpeakers.get(scan.spanId)
      if (adjacent) {
        speaker = adjacent
        confidence = 'adjacent-tag'
      }
    }

    // 1a/1b. Same-sentence named tag.
    const named = speaker ? null : findNamedTag(scan.unquoted, matchers)
    if (!speaker && named) {
      speaker = named
      confidence = 'tag'
    }

    // 1c. Same-sentence pronoun tag ("he said"): resolve against POSITIVE
    //     gender evidence first — the fresh narration name, then recent
    //     speakers. A no-evidence fallback to the last-named character runs
    //     only when nobody in the scene matches the pronoun, so "Marcus
    //     watched her leave. 'Stop,' she said." can't hand Marcus the line
    //     once anyone female is established.
    if (!speaker && pronoun) {
      // A narration name only anchors a pronoun while it's fresh — this
      // paragraph or the one before.
      const fresh = lastNamedInNarration
        && (sentence.block === undefined || lastNamedInNarration.block === undefined
          || sentence.block - lastNamedInNarration.block <= 1)
      if (fresh && lastNamedInNarration && evidenceSupports(genderEvidence.get(lastNamedInNarration.key), pronoun)) {
        speaker = lastNamedInNarration.key
        confidence = 'tag'
      } else {
        const candidate = recentSpeakers.find(key => key !== 'unknown'
          && evidenceSupports(genderEvidence.get(key), pronoun))
        if (candidate) {
          speaker = candidate
          confidence = 'tag'
        } else {
          // Anyone in the ledger with supporting evidence beats a
          // no-evidence guess (pre-pass often establishes characters before
          // they've spoken).
          let best: SpeakerKey | null = null
          let bestCount = 0
          let tied = false
          for (const [key, evidence] of genderEvidence) {
            if (!evidenceSupports(evidence, pronoun)) continue
            if (evidence[pronoun] > bestCount) {
              best = key
              bestCount = evidence[pronoun]
              tied = false
            } else if (evidence[pronoun] === bestCount) {
              tied = true
            }
          }
          if (tied) best = null
          if (best) {
            speaker = best
            confidence = 'tag'
          } else if (fresh && lastNamedInNarration && evidenceEmpty(genderEvidence.get(lastNamedInNarration.key))) {
            // Cold start: truly no one has evidence yet — the fresh name is
            // the best available guess.
            speaker = lastNamedInNarration.key
            confidence = 'tag'
          }
        }
      }
    }

    // 1d. Pronoun-tag elimination (sync with Go): in a two-hander, "he said"
    //     cannot be the character the ledger establishes as she — so it is
    //     the other one. Binds only with exactly two castable characters and
    //     a strict contradiction, never on absent evidence.
    if (!speaker && pronoun) {
      let excluded = 0
      let remaining: SpeakerKey | 'ambiguous' | null = null
      for (const entry of roster) {
        const evidence = genderEvidence.get(entry.key)
        const contradicts = (['he', 'she', 'they'] as const)
          .some(other => other !== pronoun && evidenceSupports(evidence, other))
        if (contradicts) excluded++
        else remaining = remaining === null ? entry.key : 'ambiguous'
      }
      if (excluded > 0 && remaining && remaining !== 'ambiguous') {
        speaker = remaining
        confidence = 'tag'
      }
    }

    // 2. Pre-quote tag / action beat: name in the unquoted text before the
    //    quote opens, or in the immediately preceding narration sentence of
    //    the same paragraph.
    if (!speaker && scan.quoteOpensHere && !scan.startsInsideQuote) {
      const beforeHits = findRosterHits(scan.unquotedBeforeQuote, matchers)
      if (beforeHits.length) {
        speaker = beforeHits[beforeHits.length - 1].key
        confidence = 'pretag'
      } else if (i > 0 && scans[i - 1].kind === 'narration' && sentences[i - 1].block === sentence.block) {
        const prevHits = findRosterHits(sentences[i - 1].text, matchers)
        if (prevHits.length === 1) {
          speaker = prevHits[0].key
          confidence = 'pretag'
        } else if (prevHits.length === 0) {
          const lead = findLeadingPronoun(sentences[i - 1].text)
          if (lead) {
            speaker = resolveStandalonePronoun(i - 1, lead)
            if (speaker) confidence = 'pretag'
          }
        }
      }
    }

    // 3. Quote continuation: the segmenter split inside the quote, or the
    //    speech continued across a paragraph boundary.
    if (!speaker && scan.startsInsideQuote && lastSpeaker) {
      speaker = lastSpeaker
      confidence = 'continuation'
    }

    // 3b. One paragraph, one speaker: further dialogue in a paragraph whose
    //     earlier dialogue already resolved to a character continues that
    //     character ("A," she said. "B." "C.").
    if (!speaker && paraCharSpeaker) {
      speaker = paraCharSpeaker
      confidence = 'continuation'
    }

    // 4. Nearby mention within this paragraph. A previous paragraph is held
    //    until after turn-taking: in alternating dialogue, an action beat for
    //    speaker A commonly precedes speaker B's answer and must not steal it.
    if (!speaker) {
      for (let j = i - 1; j >= 0 && sentences[j].block === sentence.block; j--) {
        if (scans[j].kind !== 'narration') continue
        const hits = findRosterHits(sentences[j].text, matchers)
        if (hits.length === 1) {
          speaker = hits[0].key
          confidence = 'nearby'
          break
        }
        if (hits.length > 1) break
      }
    }

    // 5. Alternation: an untagged fresh dialogue paragraph answers the
    //    previous paragraph's speaker with the other of the two most recent
    //    speakers. Applies in any scene — multi-party scenes going all
    //    narrator is worse than an occasional wrong hand-off.
    if (!speaker && newParagraph && recentSpeakers.length === 2
      && prevParaSpeaker && prevParaSpeaker === recentSpeakers[0]) {
      speaker = recentSpeakers[1]
      confidence = 'alternation'
    }

    // 5b. Monologue continuation: with exactly one speaker active in the
    //     scene, an untagged dialogue paragraph continues that speaker.
    if (!speaker && newParagraph && sceneSpeakers.size === 1
      && prevParaSpeaker && sceneSpeakers.has(prevParaSpeaker)) {
      speaker = prevParaSpeaker
      confidence = 'alternation'
    }

    // 5c. Previous-paragraph mention is a last-resort local hint after
    // stronger conversational continuity has had its chance.
    if (!speaker && sentence.block !== undefined) {
      const scope = sentence.block - 1
      for (let j = i - 1; j >= 0; j--) {
        if (sentences[j].block !== scope) continue
        if (scans[j].kind !== 'narration') continue
        const hits = findRosterHits(sentences[j].text, matchers)
        if (hits.length === 1) {
          speaker = hits[0].key
          confidence = 'nearby'
          break
        }
        if (hits.length > 1) break
      }
    }

    // 6. Unknown.
    if (!speaker) {
      speaker = 'unknown'
      confidence = 'none'
    }

    // A pronoun tag observed alongside a confident resolution feeds the
    // gender ledger (guessed continuations/alternations don't — a wrong
    // hand-off must not compound into wrong voices later).
    if (pronoun && speaker !== 'unknown'
      && (confidence === 'tag' || confidence === 'adjacent-tag' || confidence === 'pretag' || confidence === 'nearby')) {
      bumpEvidence(speaker, pronoun)
    }

    // Tagged sentences name people in their unquoted parts too ("," Marcus
    // said.) — remember them for later pronoun tags.
    if (scan.unquoted) {
      const hits = findRosterHits(scan.unquoted, matchers)
      if (hits.length) lastNamedInNarration = { key: hits[hits.length - 1].key, block: sentence.block }
    }

    out.push({ from: sentence.from, speaker, kind: scan.kind, confidence, quotedRanges: scan.quotedRanges })

    let memory = PAST_TAG_RE.test(scan.unquoted)
    if (!memory && scan.spanId !== null && adjacentSpanMemory.has(scan.spanId)) {
      memory = true
    }
    if (!memory && confidence === 'pretag' && i > 0 && scans[i - 1].kind === 'narration'
      && ANCHOR_PLUPERFECT_RE.test(sentences[i - 1].text)) {
      memory = true
    }
    if (!memory && prevMemory && sentence.block !== undefined && sentence.block === prevMemoryBlock) {
      memory = true
    }
    if (!memory && confidence === 'continuation' && prevMemory
      && sentence.block !== undefined && prevMemoryBlock !== undefined && sentence.block - prevMemoryBlock <= 1) {
      memory = true
    }
    prevMemory = memory
    prevMemoryBlock = sentence.block

    lastSpeaker = speaker
    if (speaker !== 'unknown' && speaker !== 'narrator' && !memory) {
      paraCharSpeaker = speaker
      sceneSpeakers.add(speaker)
      if (recentSpeakers[0] !== speaker) {
        recentSpeakers = [speaker, ...recentSpeakers.filter(key => key !== speaker)].slice(0, 2)
      }
    }
  }

  // Self-introduction (sync with Go): a quote opening with "This is <name>"
  // names its own speaker — the phone-call convention a reader applies
  // without thinking.
  for (let i = 0; i < out.length; i++) {
    if (out[i].kind === 'narration' || !scans[i].quoteOpensHere) continue
    if (TIER_RANK[out[i].confidence] >= TIER_RANK['tag']) continue
    const m = SELF_INTRO.exec(sentences[i].text)
    if (!m) continue
    const hits = findRosterHits(m[1], matchers)
    if (hits.length > 0 && hits.every(h => h.key === hits[0].key)) {
      out[i] = { ...out[i], speaker: hits[0].key, confidence: 'tag' }
    }
  }

  // Backfill: a tag anywhere in a quote span names the whole span. The
  // segmenter often splits “Stop. Now,” he said. so the tag lands in a later
  // sentence than the speech's start.
  const spanSpeaker = new Map<number, SpeakerKey>()
  for (let i = 0; i < out.length; i++) {
    const spanId = scans[i].spanId
    if (spanId !== null && out[i].speaker !== 'unknown' && out[i].speaker !== 'narrator' && !spanSpeaker.has(spanId)) {
      spanSpeaker.set(spanId, out[i].speaker)
    }
  }
  for (let i = 0; i < out.length; i++) {
    const spanId = scans[i].spanId
    if (spanId === null || out[i].speaker !== 'unknown') continue
    const speaker = spanSpeaker.get(spanId)
    if (speaker) out[i] = { ...out[i], speaker, confidence: 'continuation' }
  }

  // One paragraph, one speaker (post-pass): when a paragraph's dialogue
  // resolved to exactly one character, its remaining unknown dialogue joins
  // that character — this fixes the backward case ("A." "B," Renee said.)
  // that the forward paragraph rule can't see.
  let blockStart = 0
  while (blockStart < out.length) {
    const block = sentences[blockStart].block
    let blockEnd = blockStart
    while (blockEnd < out.length && sentences[blockEnd].block === block) blockEnd++
    const blockSpeakers = new Set<SpeakerKey>()
    for (let j = blockStart; j < blockEnd; j++) {
      const s = out[j].speaker
      if (out[j].kind !== 'narration' && s !== 'unknown' && s !== 'narrator') blockSpeakers.add(s)
    }
    if (blockSpeakers.size === 1) {
      const only = [...blockSpeakers][0]
      for (let j = blockStart; j < blockEnd; j++) {
        if (out[j].kind !== 'narration' && out[j].speaker === 'unknown') {
          out[j] = { ...out[j], speaker: only, confidence: 'continuation' }
        }
      }
    }
    blockStart = blockEnd
  }

  applyTrail(out, sentences)

  for (const attributed of out) {
    lineCounts.set(attributed.speaker, (lineCounts.get(attributed.speaker) ?? 0) + 1)
  }

  return { sentences: out, lineCounts, genderEvidence }
}

// Convenience for roster construction: the canonical speaker key for a
// character name.
export function speakerKeyFor(name: string): SpeakerKey {
  return `char:${name.trim().toLocaleLowerCase()}`
}
