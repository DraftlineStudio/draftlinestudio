// The bracketed-alternation pass: dialogue paragraphs between tagged
// anchors follow the conversational trail — different speakers an odd
// spacing apart alternate directly, a same-speaker bracket borrows the
// nearest parity-consistent counter-voice, and the alternation continues
// past the outermost anchors. Kept in sync with the Go attributor
// (internal/dialogue/trail.go).

import type { AttributedSentence, AttributionInput, SpeakerKey } from './attribution'
import { SCENE_SEPARATOR } from './attribution'

type DiaBlock = { block: number | undefined; speaker: SpeakerKey | '' | '\u0000conflict'; firstIdx: number }
type Anchor = { pos: number; speaker: SpeakerKey }

export function applyTrail(out: AttributedSentence[], sentences: AttributionInput[]): void {
  const bindingTier = new Set(['tag', 'adjacent-tag', 'pretag'])
  const blocks: DiaBlock[] = []
  const blockOf = new Map<number | undefined, number>()
  for (let i = 0; i < out.length; i++) {
    if (out[i].kind === 'narration') continue
    const b = sentences[i].block
    let idx = blockOf.get(b)
    if (idx === undefined) {
      idx = blocks.length
      blockOf.set(b, idx)
      blocks.push({ block: b, speaker: '', firstIdx: i })
    }
    if (bindingTier.has(out[i].confidence) && out[i].speaker !== 'unknown' && out[i].speaker !== 'narrator') {
      if (blocks[idx].speaker === '') blocks[idx].speaker = out[i].speaker
      else if (blocks[idx].speaker !== out[i].speaker) blocks[idx].speaker = '\u0000conflict'
    }
  }

  const fill = (from: number, to: number, first: SpeakerKey, other: SpeakerKey) => {
    for (let k = from; k <= to; k++) {
      if (blocks[k].speaker !== '') continue
      const speaker = (k - from) % 2 === 1 ? other : first
      for (let i = blocks[k].firstIdx; i < out.length && sentences[i].block === blocks[k].block; i++) {
        if (out[i].kind !== 'narration' &&
          (out[i].speaker === 'unknown' || out[i].confidence === 'alternation' || out[i].confidence === 'nearby')) {
          out[i] = { ...out[i], speaker, confidence: 'trail' }
        }
      }
    }
  }

  let runStart = 0
  while (runStart < blocks.length) {
    let runEnd = runStart
    while (runEnd + 1 < blocks.length) {
      const a = blocks[runEnd].block
      const b = blocks[runEnd + 1].block
      if (a === undefined || b === undefined || b - a > 2) break
      let separated = false
      for (let i = blocks[runEnd].firstIdx; i < blocks[runEnd + 1].firstIdx; i++) {
        if (SCENE_SEPARATOR.test(sentences[i].text)) { separated = true; break }
      }
      if (separated) break
      runEnd++
    }

    const anchors: Anchor[] = []
    let conflict = false
    for (let k = runStart; k <= runEnd; k++) {
      const sp = blocks[k].speaker
      if (sp === '') continue
      if (sp === '\u0000conflict') { conflict = true; break }
      anchors.push({ pos: k, speaker: sp })
    }
    if (!conflict) {
      const nearestOther = (speaker: SpeakerKey, edge: number, leftward: boolean): SpeakerKey | '' => {
        let other: SpeakerKey | '' = ''
        let bestDist = Number.MAX_SAFE_INTEGER
        for (const cand of anchors) {
          if (cand.speaker === speaker) continue
          const dist = leftward ? edge - cand.pos : cand.pos - edge
          if (dist > 0 && dist % 2 === 1 && dist < bestDist) {
            other = cand.speaker
            bestDist = dist
          }
        }
        return other
      }
      for (let a = 0; a + 1 < anchors.length; a++) {
        const left = anchors[a]
        const right = anchors[a + 1]
        const gap = right.pos - left.pos
        if (gap < 2) continue
        if (left.speaker !== right.speaker && gap % 2 === 1) {
          fill(left.pos + 1, right.pos - 1, right.speaker, left.speaker)
        } else if (left.speaker === right.speaker && gap % 2 === 0) {
          let other: SpeakerKey | '' = ''
          let bestDist = Number.MAX_SAFE_INTEGER
          for (const cand of anchors) {
            if (cand.speaker === left.speaker) continue
            let dist: number
            if (cand.pos < left.pos) dist = left.pos - cand.pos
            else if (cand.pos > right.pos) dist = cand.pos - right.pos
            else continue
            if (dist % 2 === 1 && dist < bestDist) {
              other = cand.speaker
              bestDist = dist
            }
          }
          if (other) fill(left.pos + 1, right.pos - 1, other, left.speaker)
        }
      }
      if (anchors.length > 0) {
        const first = anchors[0]
        if (first.pos > runStart) {
          const other = nearestOther(first.speaker, first.pos, false)
          if (other) {
            const lead = (first.pos - runStart) % 2 === 1 ? other : first.speaker
            fill(runStart, first.pos - 1, lead, lead === first.speaker ? other : first.speaker)
          }
        }
        const last = anchors[anchors.length - 1]
        if (last.pos < runEnd) {
          const other = nearestOther(last.speaker, last.pos, true)
          if (other) fill(last.pos + 1, runEnd, other, last.speaker)
        }
      }
    }
    runStart = runEnd + 1
  }
}
