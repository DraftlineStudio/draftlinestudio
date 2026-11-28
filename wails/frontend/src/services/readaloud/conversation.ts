// Conversation-state resolution, the Read Aloud twin of the Go resolver
// (internal/dialogue/conversation.go). One deliberate divergence: the Go
// resolver consumes the fact ledger's presence timeline (plotwalk
// NarrationPresenceTimeline); playback has no ledger, so this twin keeps the
// resolver's internal narration reading. The cascade only records explicit
// evidence; this layer tracks who is present, who is talking with whom, and
// who was just addressed, then resolves untagged turns the way a reader
// does — or records honest ambiguity with its real candidates.

import type { AttributedSentence, AttributionInput, Matcher, QuoteScan, SpeakerKey } from './attribution'
import {
  ANCHOR_PLUPERFECT_RE, PAST_TAG_RE, SCENE_SEPARATOR, findRosterHits,
} from './attribution'

// Stronger tiers first, mirroring the Go attributor's tierRank.
const TIER_RANK: Record<string, number> = {
  tag: 7, 'adjacent-tag': 6, pretag: 5, inferred: 4, trail: 4, nearby: 3,
  continuation: 2, alternation: 1, ambiguous: 1, none: 0,
}

// The name span of a self-introduction at a quote's opening
// ("This is Commissioner Varga.", "It's Mara.").
const SELF_INTRO = /[“"']\s*(?:This is|It[’']s|It is)\s+([^."”,!?]{2,50})/

// A vocative that opens a quote ("Mara, come here") or closes one.
const LEADING_ADDRESS = /[“"']\s*(\p{Lu}[\w'’]*(?:\s+\p{Lu}[\w'’]*)?)\s*,/gu
const TRAILING_ADDRESS = /,\s*(\p{Lu}[\w'’]*(?:\s+\p{Lu}[\w'’]*)?)\s*[,.!?…]*\s*[”"']/gu

// A narration beat that takes its subject out of the conversation.
const EXIT_BEAT = /\b(?:walked out|walked away|left the room|left the house|stepped out|stepped outside|was gone|were gone|drove off|drove away|hung up|walked off)\b/i

// Conjoined or accompanied leading subjects ("Mara and Quill stepped…",
// "Mara entered with Quill…").
const SUBJECT_GAP = /^(?:[\s,]*(?:and\s+|with\s+)?|\s+\w+(?:\s+\w+)?\s+with\s+)$/

export function applySelfIntroductions(
  out: AttributedSentence[],
  sentences: AttributionInput[],
  scans: QuoteScan[],
  matchers: Matcher[],
): void {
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
}

function uniqueKey(hits: ReturnType<typeof findRosterHits>): SpeakerKey | '' {
  if (hits.length === 0) return ''
  return hits.every(h => h.key === hits[0].key) ? hits[0].key : ''
}

function addressedKeys(text: string, matchers: Matcher[]): Set<SpeakerKey> {
  const keys = new Set<SpeakerKey>()
  for (const re of [LEADING_ADDRESS, TRAILING_ADDRESS]) {
    re.lastIndex = 0
    for (const m of text.matchAll(re)) {
      const key = uniqueKey(findRosterHits(m[1], matchers))
      if (key) keys.add(key)
    }
  }
  return keys
}

// The roster keys forming a narration sentence's leading, possibly
// conjoined, subject.
function leadingSubjects(text: string, matchers: Matcher[]): SpeakerKey[] {
  const hits = [...findRosterHits(text, matchers)].sort((a, b) => a.index - b.index)
  const keys: SpeakerKey[] = []
  const seen = new Set<SpeakerKey>()
  let end = 0
  for (const h of hits) {
    // Overlapping aliases of split roster entries can start inside an
    // already-consumed hit; they are the same prose, not a new subject.
    if (h.index < end && h.index !== 0) continue
    if (h.index === 0 || (keys.length > 0 && SUBJECT_GAP.test(text.slice(end, h.index)))) {
      if (!seen.has(h.key)) {
        keys.push(h.key)
        seen.add(h.key)
      }
      if (h.index + h.length > end) end = h.index + h.length
      continue
    }
    break
  }
  return keys
}

interface ConvTurn {
  block: number | undefined
  first: number
  last: number
  speaker: SpeakerKey | ''
  memory: boolean
  address: Set<SpeakerKey>
}

export function applyConversation(
  out: AttributedSentence[],
  sentences: AttributionInput[],
  scans: QuoteScan[],
  matchers: Matcher[],
): void {
  let participants = new Set<SpeakerKey>()
  let present = new Set<SpeakerKey>()
  let lastResolved: ConvTurn | null = null
  let lastAddressee: SpeakerKey | '' = ''
  let prevTurnResolved = false

  const reset = () => {
    participants = new Set()
    present = new Set()
    lastResolved = null
    lastAddressee = ''
    prevTurnResolved = false
  }

  const turns: ConvTurn[] = []
  let turnOf = -1
  for (let i = 0; i < sentences.length; i++) {
    if (SCENE_SEPARATOR.test(sentences[i].text)) {
      turns.push({ block: undefined, first: i, last: i, speaker: '', memory: false, address: new Set() })
      turnOf = -1
      continue
    }
    if (out[i].kind === 'narration') {
      turnOf = -1
      continue
    }
    if (turnOf >= 0 && turns[turnOf].block === sentences[i].block) {
      turns[turnOf].last = i
      continue
    }
    turns.push({ block: sentences[i].block, first: i, last: i, speaker: '', memory: false, address: new Set() })
    turnOf = turns.length - 1
  }

  let cursor = 0
  const consumeNarration = (upto: number) => {
    for (; cursor < upto; cursor++) {
      const i = cursor
      if (out[i].kind !== 'narration' || SCENE_SEPARATOR.test(sentences[i].text)) continue
      for (const key of leadingSubjects(sentences[i].text, matchers)) {
        if (EXIT_BEAT.test(sentences[i].text)) {
          present.delete(key)
          participants.delete(key)
        } else {
          present.add(key)
        }
      }
    }
  }

  const turnTier = (turn: ConvTurn): string => {
    let best = 'none'
    for (let i = turn.first; i <= turn.last; i++) {
      if (out[i].kind === 'narration') continue
      if (TIER_RANK[out[i].confidence] > TIER_RANK[best]) best = out[i].confidence
    }
    return best
  }

  for (const turn of turns) {
    if (turn.block === undefined) {
      consumeNarration(turn.first)
      cursor = turn.last + 1
      reset()
      continue
    }
    consumeNarration(turn.first)
    cursor = turn.last + 1

    for (let i = turn.first; i <= turn.last; i++) {
      if (out[i].kind === 'narration') continue
      for (const key of addressedKeys(sentences[i].text, matchers)) turn.address.add(key)
      if (PAST_TAG_RE.test(scans[i].unquoted)) turn.memory = true
      if (out[i].speaker !== 'unknown' && out[i].speaker !== 'narrator') {
        if (!turn.speaker || TIER_RANK[out[i].confidence] > TIER_RANK[turnTier(turn)]) {
          turn.speaker = out[i].speaker
        }
      }
    }
    if (turn.first > 0 && out[turn.first - 1].kind === 'narration'
      && sentences[turn.first - 1].block === turn.block
      && ANCHOR_PLUPERFECT_RE.test(sentences[turn.first - 1].text)) {
      turn.memory = true
    }
    if (turn.memory) {
      prevTurnResolved = false
      continue
    }

    if (turn.speaker) {
      // A speaker who keeps talking keeps talking to the same person — the
      // standing addressee survives same-speaker continuation.
      participants.add(turn.speaker)
      present.add(turn.speaker)
      let newAddressee: SpeakerKey | '' = ''
      for (const key of turn.address) {
        if (key !== turn.speaker) {
          newAddressee = key
          participants.add(key)
          present.add(key)
          break
        }
      }
      if (!newAddressee && lastResolved && lastResolved.speaker !== turn.speaker) {
        newAddressee = lastResolved.speaker
      }
      if (newAddressee) {
        lastAddressee = newAddressee
      } else if (!lastResolved || lastResolved.speaker !== turn.speaker || lastAddressee === turn.speaker) {
        lastAddressee = ''
      }
      lastResolved = turn
      prevTurnResolved = true
      continue
    }

    let resolved: SpeakerKey | '' = ''
    let candidates: SpeakerKey[] = []
    if (prevTurnResolved && lastResolved
      && (turn.block as number) - (lastResolved.block as number) <= 6) {
      if (lastAddressee && lastAddressee !== lastResolved.speaker && !turn.address.has(lastAddressee)) {
        resolved = lastAddressee
      } else {
        const pool = new Set<SpeakerKey>([...participants, ...present])
        pool.delete(lastResolved.speaker as SpeakerKey)
        for (const key of turn.address) pool.delete(key)
        if (pool.size === 1) {
          resolved = [...pool][0]
        } else if (pool.size >= 2) {
          candidates = [...pool].sort()
        }
      }
    }

    if (resolved) {
      for (let i = turn.first; i <= turn.last; i++) {
        if (out[i].kind !== 'narration' && out[i].speaker === 'unknown') {
          out[i] = { ...out[i], speaker: resolved, confidence: 'inferred' }
        }
      }
      turn.speaker = resolved
      participants.add(resolved)
      present.add(resolved)
      if (lastResolved && lastResolved.speaker !== resolved) {
        lastAddressee = lastResolved.speaker
      }
      lastResolved = turn
      prevTurnResolved = true
    } else if (candidates.length >= 2) {
      for (let i = turn.first; i <= turn.last; i++) {
        if (out[i].kind !== 'narration' && out[i].speaker === 'unknown') {
          out[i] = { ...out[i], confidence: 'ambiguous', candidates: [...candidates] }
        }
      }
      prevTurnResolved = false
    } else {
      prevTurnResolved = false
    }
  }
}
