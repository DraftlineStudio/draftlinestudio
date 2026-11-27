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
		// Bound anchors in this run, in order.
		type anchor struct {
			pos     int
			speaker string
		}
		var anchors []anchor
		conflict := false
		for k := runStart; k <= runEnd; k++ {
			switch blocks[k].speaker {
			case "":
			case "\x00conflict":
				conflict = true
			default:
				anchors = append(anchors, anchor{pos: k, speaker: blocks[k].speaker})
			}
		}
		if !conflict {
			fill := func(from, to int, first string, other string) {
				for k := from; k <= to; k++ {
					if blocks[k].speaker != "" {
						continue
					}
					speaker := first
					if (k-from)%2 == 1 {
						speaker = other
					}
					for i := blocks[k].firstIdx; i < len(out) && sentences[i].block == blocks[k].block; i++ {
						if out[i].kind != "narration" && (out[i].speaker == speakerUnknown || out[i].confidence == "alternation" || out[i].confidence == "nearby") {
							out[i].speaker = speaker
							out[i].confidence = "trail"
						}
					}
				}
			}
			nearestOther := func(speaker string, edge int, leftward bool) string {
				other := ""
				bestDist := 1 << 30
				for _, cand := range anchors {
					if cand.speaker == speaker {
						continue
					}
					dist := cand.pos - edge
					if leftward {
						dist = edge - cand.pos
					}
					if dist > 0 && dist%2 == 1 && dist < bestDist {
						other = cand.speaker
						bestDist = dist
					}
				}
				return other
			}
			for a := 0; a+1 < len(anchors); a++ {
				left, right := anchors[a], anchors[a+1]
				gap := right.pos - left.pos
				if gap < 2 {
					continue
				}
				switch {
				case left.speaker != right.speaker && gap%2 == 1:
					// A … B with odd spacing: strict two-voice alternation.
					fill(left.pos+1, right.pos-1, right.speaker, left.speaker)
				case left.speaker == right.speaker && gap%2 == 0:
					// A … A with even spacing: the counter-voice is the nearest
					// parity-consistent other-voiced anchor in this run.
					other := ""
					bestDist := 1 << 30
					for _, cand := range anchors {
						if cand.speaker == left.speaker {
							continue
						}
						var dist, offset int
						if cand.pos < left.pos {
							dist, offset = left.pos-cand.pos, left.pos-cand.pos
						} else if cand.pos > right.pos {
							dist, offset = cand.pos-right.pos, cand.pos-right.pos
						} else {
							continue
						}
						if offset%2 == 1 && dist < bestDist {
							other = cand.speaker
							bestDist = dist
						}
					}
					if other != "" {
						fill(left.pos+1, right.pos-1, other, left.speaker)
					}
				}
			}
			// Leading and trailing gaps continue the alternation past the
			// outermost anchors when a parity-consistent counter-voice exists.
			if len(anchors) > 0 {
				first := anchors[0]
				if first.pos > runStart {
					if other := nearestOther(first.speaker, first.pos, false); other != "" {
						lead := first.speaker
						if (first.pos-runStart)%2 == 1 {
							lead = other
						}
						fill(runStart, first.pos-1, lead, pickOther(lead, first.speaker, other))
					}
				}
				last := anchors[len(anchors)-1]
				if last.pos < runEnd {
					if other := nearestOther(last.speaker, last.pos, true); other != "" {
						fill(last.pos+1, runEnd, other, last.speaker)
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

// pickOther returns whichever of a and b is not lead.
func pickOther(lead, a, b string) string {
	if lead == a {
		return b
	}
	return a
}
