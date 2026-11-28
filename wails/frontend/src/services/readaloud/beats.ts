import type { AttributedSentence, AttributionInput, QuoteScan, SpeakerKey } from './attribution'

interface BeatHit {
  key: SpeakerKey
  index: number
  length: number
}

const directedBeat = /^\s+(?:(?:looked|glanced|stared|glared|peered|gazed|grinned|smiled|laughed)\s+at|(?:turned|nodded|gestured|pointed|spoke)\s+to|broke\s+the\s+news\s+to)\s+/i
const speechTo = /^(?:(?:spoke|called|explained|reported|replied)\s+to|broke\s+the\s+news\s+to)$/i
const possessiveBeat = /^\s*(her|his|their)\s+(?:mouth|jaw|lips|eyes|brows|face|head|hands?|shoulders|voice)\b/i

export function namedBeatSpeaker(beat: string, hits: BeatHit[]): SpeakerKey | null {
  if (hits.length === 1) return hits[0].key
  const first = hits[0]
  if (first && !beat.slice(0, first.index).trim() && directedBeat.test(beat.slice(first.index + first.length))) {
    return first.key
  }
  return null
}

export function possessiveBeatPronoun(beat: string): 'she' | 'he' | 'they' | null {
  const match = possessiveBeat.exec(beat)
  if (!match) return null
  const possessive = match[1].toLowerCase()
  return possessive === 'her' ? 'she' : possessive === 'his' ? 'he' : 'they'
}

export function previousAddressee(
  i: number,
  sentences: AttributionInput[],
  scans: QuoteScan[],
  out: AttributedSentence[],
  findHits: (beat: string) => BeatHit[],
): SpeakerKey | null {
  const currentBlock = sentences[i].block
  if (currentBlock === undefined) return null
  let j = i - 1
  while (j >= 0 && sentences[j].block === currentBlock) j--
  if (j < 0 || sentences[j].block !== currentBlock - 1 || out[j].kind === 'narration') return null

  const { speaker } = out[j]
  const block = sentences[j].block
  const span = scans[j].spanId
  while (j > 0 && sentences[j - 1].block === block && scans[j - 1].spanId === span) j--
  let beat = scans[j].unquotedBeforeQuote
  if (!beat.trim() && j > 0 && sentences[j - 1].block === block && scans[j - 1].kind === 'narration') {
    beat = sentences[j - 1].text
  }
  const hits = findHits(beat)
  if (hits.length < 2 || hits[0].key !== speaker || beat.slice(0, hits[0].index).trim()) return null
  const first = hits[0]
  const last = hits[hits.length - 1]
  const between = beat.slice(first.index + first.length, last.index)
  if (last.key === speaker || !speechTo.test(between.trim()) || !/^[. \t]*$/.test(beat.slice(last.index + last.length))) {
    return null
  }
  return last.key
}
