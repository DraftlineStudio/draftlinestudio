// The bracketed-alternation pass: a run of dialogue paragraphs whose tags
// name exactly two voices, alternating consistently, carries every untagged
// paragraph between them by parity — the dialogue trail a reader follows.
// Kept in sync with the Go attributor (internal/dialogue/trail.go).

import type { AttributedSentence, AttributionInput, SpeakerKey } from './attribution'
import { SCENE_SEPARATOR } from './attribution'

export function applyTrail(out: AttributedSentence[], sentences: AttributionInput[]): void {
    type DiaBlock = { block: number | undefined; speaker: SpeakerKey | '' | '\u0000conflict'; firstIdx: number }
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
      const voices = new Map<SpeakerKey, number>()
      let consistent = true
      for (let k = runStart; k <= runEnd; k++) {
        const sp = blocks[k].speaker
        if (sp === '') continue
        if (sp === '\u0000conflict') { consistent = false; break }
        const parity = (k - runStart) % 2
        const seen = voices.get(sp)
        if (seen !== undefined) {
          if (seen !== parity) { consistent = false; break }
        } else voices.set(sp, parity)
      }
      if (consistent && voices.size === 2) {
        const byParity: (SpeakerKey | undefined)[] = []
        for (const [sp, parity] of voices) byParity[parity] = sp
        for (let k = runStart; k <= runEnd; k++) {
          if (blocks[k].speaker !== '') continue
          const fill = byParity[(k - runStart) % 2]
          if (!fill) continue
          for (let i = blocks[k].firstIdx; i < out.length && sentences[i].block === blocks[k].block; i++) {
            if (out[i].kind !== 'narration' &&
              (out[i].speaker === 'unknown' || out[i].confidence === 'alternation' || out[i].confidence === 'nearby')) {
              out[i] = { ...out[i], speaker: fill, confidence: 'trail' }
            }
          }
        }
      }
      runStart = runEnd + 1
    }
}
