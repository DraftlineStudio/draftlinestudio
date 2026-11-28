package dialogue

import (
	"regexp"
	"strings"
)

var directedBeat = regexp.MustCompile(`(?i)^\s+(?:(?:looked|glanced|stared|glared|peered|gazed|grinned|smiled|laughed)\s+at|(?:turned|nodded|gestured|pointed|spoke)\s+to|broke\s+the\s+news\s+to)\s+`)
var speechTo = regexp.MustCompile(`(?i)^(?:(?:spoke|called|explained|reported|replied)\s+to|broke\s+the\s+news\s+to)$`)
var possessiveBeat = regexp.MustCompile(`(?i)^\s*(her|his|their)\s+(?:mouth|jaw|lips|eyes|brows|face|head|hands?|shoulders|voice)\b`)

func namedBeatSpeaker(beat string, hits []rosterHit) string {
	if len(hits) == 1 {
		return hits[0].key
	}
	if len(hits) > 1 && strings.TrimSpace(beat[:hits[0].index]) == "" &&
		directedBeat.MatchString(beat[hits[0].index+hits[0].length:]) {
		return hits[0].key
	}
	return ""
}

func possessiveBeatPronoun(beat string) pronounIdx {
	match := possessiveBeat.FindStringSubmatch(beat)
	if match == nil {
		return pronounNone
	}
	switch strings.ToLower(match[1]) {
	case "her":
		return pronounShe
	case "his":
		return pronounHe
	default:
		return pronounThey
	}
}

func previousAddressee(i int, sentences []sentence, scans []quoteScan, out []attributedSentence, matchers []matcher) string {
	j := i - 1
	for j >= 0 && sentences[j].block == sentences[i].block {
		j--
	}
	if j < 0 || sentences[j].block != sentences[i].block-1 || out[j].kind == "narration" {
		return ""
	}
	block, speaker, span := sentences[j].block, out[j].speaker, scans[j].spanID
	for j > 0 && sentences[j-1].block == block && scans[j-1].spanID == span {
		j--
	}
	beat := scans[j].unquotedBeforeQuote
	if strings.TrimSpace(beat) == "" && j > 0 && sentences[j-1].block == block && scans[j-1].kind == "narration" {
		beat = sentences[j-1].text
	}
	hits := findRosterHits(beat, matchers)
	if len(hits) > 1 && hits[0].key == speaker && strings.TrimSpace(beat[:hits[0].index]) == "" {
		last := hits[len(hits)-1]
		between := beat[hits[0].index+hits[0].length : last.index]
		if last.key != speaker && speechTo.MatchString(strings.TrimSpace(between)) &&
			strings.Trim(beat[last.index+last.length:], ". \t") == "" {
			return last.key
		}
	}
	return ""
}
