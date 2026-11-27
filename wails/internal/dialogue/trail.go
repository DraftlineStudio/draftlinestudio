package dialogue

// The bracketed-alternation pass: a run of dialogue paragraphs whose tags
// name exactly two voices, alternating consistently, carries every untagged
// paragraph between them by parity — the dialogue trail a reader follows.
// Kept in sync with the Read Aloud twin (trail.ts).

func applyTrail(out []attributedSentence, sentences []sentence, scans []quoteScan) {
	type diaBlock struct {
		block    int
		speaker  string // bound speaker from a tag-grade tier, "" otherwise
		firstIdx int
	}
	bindingTier := map[string]bool{"tag": true, "adjacent-tag": true, "pretag": true}
	var blocks []diaBlock
	blockOf := map[int]int{} // block ordinal → index in blocks
	for i := range out {
		if out[i].kind == "narration" {
			continue
		}
		b := sentences[i].block
		idx, ok := blockOf[b]
		if !ok {
			idx = len(blocks)
			blockOf[b] = idx
			blocks = append(blocks, diaBlock{block: b, firstIdx: i})
		}
		if bindingTier[out[i].confidence] && out[i].speaker != speakerUnknown && out[i].speaker != speakerNarrator {
			if blocks[idx].speaker == "" {
				blocks[idx].speaker = out[i].speaker
			} else if blocks[idx].speaker != out[i].speaker {
				blocks[idx].speaker = "\x00conflict"
			}
		}
	}
	runStart := 0
	for runStart < len(blocks) {
		runEnd := runStart
		for runEnd+1 < len(blocks) && blocks[runEnd+1].block-blocks[runEnd].block <= 2 &&
			!sceneBreakBetween(sentences, scans, blocks[runEnd].firstIdx, blocks[runEnd+1].firstIdx) {
			runEnd++
		}
		voices := map[string]int{} // speaker → parity of first bound occurrence
		consistent := true
		for k := runStart; k <= runEnd; k++ {
			sp := blocks[k].speaker
			if sp == "" {
				continue
			}
			if sp == "\x00conflict" {
				consistent = false
				break
			}
			parity := (k - runStart) % 2
			if seen, ok := voices[sp]; ok {
				if seen != parity {
					consistent = false
					break
				}
			} else {
				voices[sp] = parity
			}
		}
		if consistent && len(voices) == 2 {
			byParity := [2]string{}
			for sp, parity := range voices {
				byParity[parity] = sp
			}
			for k := runStart; k <= runEnd; k++ {
				if blocks[k].speaker != "" {
					continue
				}
				fill := byParity[(k-runStart)%2]
				for i := blocks[k].firstIdx; i < len(out) && sentences[i].block == blocks[k].block; i++ {
					if out[i].kind != "narration" && (out[i].speaker == speakerUnknown || out[i].confidence == "alternation" || out[i].confidence == "nearby") {
						out[i].speaker = fill
						out[i].confidence = "trail"
					}
				}
			}
		}
		runStart = runEnd + 1
	}
}

// sceneBreakBetween reports whether a scene separator sits between two
// sentence indexes.
func sceneBreakBetween(sentences []sentence, scans []quoteScan, from, to int) bool {
	for i := from; i < to && i < len(sentences); i++ {
		if sceneSeparatorRe.MatchString(sentences[i].text) {
			return true
		}
	}
	return false
}
