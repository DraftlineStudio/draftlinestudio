package dialogue

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// Speaker attribution, a port of the Read Aloud attributor
// (frontend/src/services/readaloud/attribution.ts). The frontend copy drives
// live cast-mode playback; this one produces the persisted dialogue layer.
// Keep the two in step: every rule here has a numbered twin over there.

// Verbs that mark a dialogue tag ("...," she said). Lowercase; matched
// case-insensitively against the token next to a name or pronoun.
var tagVerbs = map[string]bool{
	"said": true, "asked": true, "replied": true, "whispered": true,
	"shouted": true, "muttered": true, "murmured": true, "cried": true,
	"called": true, "answered": true, "added": true, "continued": true,
	"snapped": true, "hissed": true, "growled": true, "breathed": true,
	"began": true, "insisted": true, "admitted": true, "agreed": true,
	"demanded": true, "offered": true, "warned": true, "told": true,
	"repeated": true, "echoed": true, "managed": true, "pressed": true,
	"countered": true, "blurted": true, "stammered": true, "sighed": true,
	"laughed": true, "spoke": true,
}

// A textblock containing only separator glyphs is a scene break.
var sceneSeparatorRe = regexp.MustCompile(`^[\s*\-–—~•#_.]+$`)

var (
	tagAfterRe       = regexp.MustCompile(`^\s*,?\s*(?:had\s+|would\s+)?([A-Za-z']+)`)
	tagBeforeRe      = regexp.MustCompile(`([A-Za-z']+)\s*$`)
	pronounTagRe     = regexp.MustCompile(`(?i)(?:^|\W)(he|she|they)\s+(?:had\s+|would\s+)?([A-Za-z']+)`)
	leadingPronounRe = regexp.MustCompile(`^(?i:(he|she|they))\b`)
)

const (
	speakerNarrator = "narrator"
	speakerUnknown  = "unknown"
)

// sentence is one segmented sentence of a chapter's plaintext.
type sentence struct {
	text  string
	start int // byte offset of the sentence within the chapter plaintext
	block int // paragraph ordinal within the chapter
}

// ── Phase B: attribution ─────────────────────────────────────────────────────

type pronounIdx int

const (
	pronounHe pronounIdx = iota
	pronounShe
	pronounThey
	pronounNone pronounIdx = -1
)

func pronounOf(word string) pronounIdx {
	switch strings.ToLower(word) {
	case "he":
		return pronounHe
	case "she":
		return pronounShe
	case "they":
		return pronounThey
	}
	return pronounNone
}

type genderEvidence [3]int

// Positive support: the pronoun has been observed for this character and is
// their majority pronoun. (Empty evidence is NOT support — guessing at
// whoever was last named is how a character ends up with the wrong voice.)
func (e *genderEvidence) supports(p pronounIdx) bool {
	if e == nil {
		return false
	}
	count := e[p]
	for i, other := range e {
		// Strict majority: tied evidence supports nobody, so a cross-gender
		// contact sentence can never flip a binding.
		if pronounIdx(i) != p && other >= count {
			return false
		}
	}
	return count > 0
}

func (e *genderEvidence) empty() bool {
	return e == nil || e[0]+e[1]+e[2] == 0
}

// Finds "<Name> said" / "said <Name>" in unquoted text; returns the speaker.
// structuralTagSpeaker recognizes dialogue tags by SYNTAX instead of verb
// vocabulary. A quote that closes on a comma followed by a leading name and
// a predicate is a tag whatever the verb ("…," Varga ventured.), and a
// possessive voice subject is an utterance by grammar ("…!" Varga's voice
// crackled.) — a voice can only speak.
func structuralTagSpeaker(text string, sentStart int, quotedRanges [][2]int, matchers []matcher) string {
	for _, r := range quotedRanges {
		start, end := r[0]-sentStart, r[1]-sentStart
		if start < 0 || end > len(text) || end <= start {
			continue
		}
		quoted := text[start:end]
		after := strings.TrimLeft(text[end:], " \t")
		hits := findRosterHits(after, matchers)
		if len(hits) == 0 || hits[0].index != 0 {
			continue
		}
		key := hits[0].key
		rest := after[hits[0].length:]
		if voiceSubjectRe.MatchString(rest) {
			return key
		}
		if commaCloseRe.MatchString(quoted) && predicateAfterRe.MatchString(rest) {
			return key
		}
	}
	return ""
}

var (
	// The quote's own text ends on a comma before its closing mark.
	commaCloseRe = regexp.MustCompile(`,\s*[\x{201D}"']$`)
	// A lowercase predicate follows the name — "Varga ventured", never
	// "Varga." ending the paragraph or "Varga Quill" starting a list.
	predicateAfterRe = regexp.MustCompile(`^\s+\p{Ll}`)
	// The name owns the voice doing the uttering.
	voiceSubjectRe = regexp.MustCompile(`^[\x{2019}']s\s+voice\b`)
)

// structuralPronounTag recognizes a comma-form pronoun tag by syntax alone
// ("…," he ventured.).
func structuralPronounTag(text string, sentStart int, quotedRanges [][2]int) pronounIdx {
	for _, r := range quotedRanges {
		start, end := r[0]-sentStart, r[1]-sentStart
		if start < 0 || end > len(text) || end <= start {
			continue
		}
		if !commaCloseRe.MatchString(text[start:end]) {
			continue
		}
		after := strings.TrimLeft(text[end:], " \t")
		if m := pronounPredicateRe.FindStringSubmatch(after); m != nil {
			return pronounOf(m[1])
		}
	}
	return pronounNone
}

var pronounPredicateRe = regexp.MustCompile(`^(he|she|they)\s+\p{Ll}`)

func findNamedTag(unquoted string, matchers []matcher) string {
	for _, hit := range findRosterHits(unquoted, matchers) {
		if after := tagAfterRe.FindStringSubmatch(unquoted[hit.index+hit.length:]); after != nil &&
			tagVerbs[strings.ToLower(after[1])] {
			return hit.key
		}
		if before := tagBeforeRe.FindStringSubmatch(unquoted[:hit.index]); before != nil &&
			tagVerbs[strings.ToLower(before[1])] {
			return hit.key
		}
	}
	return ""
}

// pastTagRe and anchorPluperfectRe spot remembered dialogue ("Ruiz had
// said", a beat opening "Ruiz had just shrugged"): such lines keep their
// speaker for playback but stay out of the live conversation's turn-taking
// state. Kept in sync with plotwalk's recalled rules and the TS twin.
// selfIntroRe captures the name span of a self-introduction at a quote's
// opening ("This is President Mercer.", "It's Varga.").
var selfIntroRe = regexp.MustCompile(`[\x{201C}"']\s*(?:This is|It[\x{2019}']s|It is)\s+([^."\x{201D},!?]{2,50})`)

var pastTagRe = regexp.MustCompile(`(?i)\b(?:had|would)\s+(?:just\s+)?(?:said|says|asked|told|replied|answered|whispered|muttered|shouted|called|added|warned|promised)\b`)

var anchorPluperfectRe = regexp.MustCompile(`^\W*\p{Lu}[\w'’]*(?:\s+\p{Lu}[\w'’]*)?\s+(?:had|would)\b`)

func findPronounTag(unquoted string) pronounIdx {
	if match := pronounTagRe.FindStringSubmatch(unquoted); match != nil &&
		tagVerbs[strings.ToLower(match[2])] {
		return pronounOf(match[1])
	}
	return pronounNone
}

func findLeadingPronoun(text string) pronounIdx {
	if match := leadingPronounRe.FindStringSubmatch(strings.TrimSpace(text)); match != nil {
		return pronounOf(match[1])
	}
	return pronounNone
}

// selfGestureNouns are nouns a possessive pronoun beside a solo name refers
// to the name's own body with ("tilted her head"); contact shapes like
// "shook her hand" stay out because the hand is usually someone else's.
var selfGestureNouns = map[string]bool{
	"head": true, "eyes": true, "eye": true, "brow": true, "brows": true,
	"jaw": true, "lips": true, "lip": true, "throat": true, "breath": true,
	"voice": true, "gaze": true, "chin": true, "nose": true, "tongue": true,
	"teeth": true, "temples": true, "shoulders": true,
}

// inSentencePronoun harvests a self-referential pronoun after a solo name in
// the same narration sentence — a reflexive, or his/her followed by a
// self-gesture noun — stopping at any other capitalized word so a
// bystander's pronoun never counts.
func inSentencePronoun(text string, after int) pronounIdx {
	fields := strings.Fields(text[after:])
	clean := func(field string) string {
		word := strings.Trim(field, ".,;:!?\"'’”—–()")
		if idx := strings.IndexAny(word, "'’"); idx > 0 {
			word = word[:idx]
		}
		return word
	}
	for i, field := range fields {
		word := clean(field)
		if word == "" {
			continue
		}
		if unicode.IsUpper([]rune(word)[0]) {
			return pronounNone
		}
		switch strings.ToLower(word) {
		case "himself":
			return pronounHe
		case "herself":
			return pronounShe
		case "his", "her":
			if i+1 < len(fields) && selfGestureNouns[strings.ToLower(clean(fields[i+1]))] {
				if strings.ToLower(word) == "his" {
					return pronounHe
				}
				return pronounShe
			}
		}
	}
	return pronounNone
}

// RosterEntry is one attributable character. Key is the canonical speaker
// key (the lowercased name); aliases are matched case-sensitively as typed.
type RosterEntry struct {
	Key     string
	Name    string
	Aliases []string
}

type attributedSentence struct {
	speaker    string // narrator | unknown | roster key
	kind       string // narration | dialogue | mixed
	confidence string // tag | adjacent-tag | pretag | inferred | continuation | ambiguous | none
	// candidates holds the plausible speakers of an ambiguous turn.
	candidates []string
	// rule and evidence record how the conversation resolver settled (or
	// declined to settle) this sentence's turn.
	rule     string
	evidence []string
}

func attributeSpeakers(sentences []sentence, roster []RosterEntry) ([]attributedSentence, []quoteScan) {
	out, scans, matchers := cascadeSpeakers(sentences, roster)
	resolveConversation(out, sentences, scans, matchers, roster, nil)
	return out, scans
}

// cascadeSpeakers runs the explicit-evidence cascade only: tags, beats,
// pronoun tags, continuations, self-introductions. Conversation-state
// resolution runs separately so a caller can supply scene presence from the
// fact ledger between the two stages.
func cascadeSpeakers(sentences []sentence, roster []RosterEntry) ([]attributedSentence, []quoteScan, []matcher) {
	scans := scanQuotes(sentences)
	matchers := buildMatchers(roster)

	out := make([]attributedSentence, 0, len(sentences))
	evidence := map[string]*genderEvidence{}

	// Scene-scoped context; reset at separator blocks.
	lastSpeaker := ""
	paraCharSpeaker := ""       // last character dialogue speaker within THIS paragraph
	var recentSpeakers []string // last two DISTINCT dialogue speakers, most recent first
	lastNamedKey := ""
	lastNamedBlock := -1

	prevMemory := false
	prevMemoryBlock := -1

	resetScene := func() {
		lastSpeaker = ""
		prevMemory = false
		prevMemoryBlock = -1
		paraCharSpeaker = ""
		recentSpeakers = nil
		lastNamedKey = ""
		lastNamedBlock = -1
	}

	bumpEvidence := func(key string, p pronounIdx) {
		e := evidence[key]
		if e == nil {
			e = &genderEvidence{}
			evidence[key] = e
		}
		e[p]++
	}

	// Pre-pass: harvest gender evidence from narration co-reference — a solo
	// character mention followed (within a paragraph) by a He/She/They-initial
	// narration sentence. Gives pronoun tags something solid to resolve
	// against from the first page.
	{
		soloKey := ""
		soloBlock := -1
		for i, sent := range sentences {
			if sceneSeparatorRe.MatchString(sent.text) {
				soloKey = ""
				continue
			}
			if scans[i].kind != "narration" {
				continue
			}
			trimmed := strings.TrimSpace(sent.text)
			if lead := findLeadingPronoun(trimmed); lead != pronounNone && soloKey != "" &&
				sent.block-soloBlock <= 1 && startsUpper(trimmed) {
				bumpEvidence(soloKey, lead)
			}
			hits := findRosterHits(sent.text, matchers)
			if len(hits) == 1 {
				soloKey, soloBlock = hits[0].key, sent.block
				if p := inSentencePronoun(sent.text, hits[0].index+hits[0].length); p != pronounNone {
					bumpEvidence(hits[0].key, p)
				}
			} else if len(hits) > 1 {
				soloKey = ""
			}
		}
	}

	// A dialogue tag is often its own segmented sentence between quotations:
	// treat that narration sentence as an attribution anchor for adjacent
	// spans in the same paragraph.
	adjacentSpanSpeakers := map[int]string{}
	adjacentSpanMemory := map[int]bool{}
	conflictedSpans := map[int]bool{}
	anchorSpan := func(spanID int, speaker string) {
		if spanID < 0 || conflictedSpans[spanID] {
			return
		}
		if existing, ok := adjacentSpanSpeakers[spanID]; ok && existing != speaker {
			delete(adjacentSpanSpeakers, spanID)
			conflictedSpans[spanID] = true
			return
		}
		adjacentSpanSpeakers[spanID] = speaker
	}
	resolveStandalonePronoun := func(index int, p pronounIdx) string {
		nearestWithoutEvidence := ""
		block := sentences[index].block
		for j := index - 1; j >= 0; j-- {
			if block-sentences[j].block > 3 {
				break
			}
			if scans[j].kind != "narration" {
				continue
			}
			hits := findRosterHits(sentences[j].text, matchers)
			for h := len(hits) - 1; h >= 0; h-- {
				key := hits[h].key
				if evidence[key].supports(p) {
					return key
				}
				if nearestWithoutEvidence == "" && evidence[key].empty() {
					nearestWithoutEvidence = key
				}
			}
		}
		type supported struct {
			key   string
			count int
		}
		var all []supported
		for key, e := range evidence {
			if e.supports(p) {
				all = append(all, supported{key, e[p]})
			}
		}
		sort.Slice(all, func(a, b int) bool {
			if all[a].count != all[b].count {
				return all[a].count > all[b].count
			}
			return all[a].key < all[b].key
		})
		if len(all) == 1 || (len(all) > 1 && all[0].count > all[1].count) {
			return all[0].key
		}
		return nearestWithoutEvidence
	}
	for i := range sentences {
		if scans[i].kind != "narration" {
			continue
		}
		sameBlock := func(index int) bool {
			return index >= 0 && index < len(sentences) && sentences[index].block == sentences[i].block
		}
		previous, next := -1, -1
		if sameBlock(i-1) && scans[i-1].kind != "narration" {
			previous = scans[i-1].spanID
		}
		if sameBlock(i+1) && scans[i+1].kind != "narration" {
			next = scans[i+1].spanID
		}
		if previous < 0 && next < 0 {
			continue
		}

		speaker := findNamedTag(sentences[i].text, matchers)
		if speaker == "" {
			if hits := findRosterHits(sentences[i].text, matchers); len(hits) > 0 && hits[0].index == 0 &&
				voiceSubjectRe.MatchString(sentences[i].text[hits[0].length:]) {
				speaker = hits[0].key
			}
		}
		p := pronounNone
		if speaker == "" {
			if p = findPronounTag(sentences[i].text); p != pronounNone {
				speaker = resolveStandalonePronoun(i, p)
			}
		}
		if speaker == "" {
			continue
		}
		anchorSpan(previous, speaker)
		anchorSpan(next, speaker)
		if pastTagRe.MatchString(sentences[i].text) {
			// "Walk away." Marsh had said that twice. — the anchored quote is
			// remembered speech, not a live turn.
			if previous >= 0 {
				adjacentSpanMemory[previous] = true
			}
			if next >= 0 {
				adjacentSpanMemory[next] = true
			}
		}
		if p != pronounNone {
			bumpEvidence(speaker, p)
		}
	}

	prevBlock := -1

	for i, sent := range sentences {
		scan := scans[i]
		newParagraph := i == 0 || sent.block != prevBlock

		if newParagraph {
			paraCharSpeaker = ""
		}
		prevBlock = sent.block

		if sceneSeparatorRe.MatchString(sent.text) {
			resetScene()
			out = append(out, attributedSentence{speaker: speakerNarrator, kind: "narration", confidence: "none"})
			continue
		}

		if scan.kind == "narration" {
			if hits := findRosterHits(sent.text, matchers); len(hits) > 0 {
				lastNamedKey, lastNamedBlock = hits[len(hits)-1].key, sent.block
			}
			out = append(out, attributedSentence{speaker: speakerNarrator, kind: "narration", confidence: "none"})
			continue
		}

		// Dialogue or mixed — rules in order, first hit wins.
		speaker := ""
		confidence := "none"
		p := findPronounTag(scan.unquoted)
		if p == pronounNone {
			p = structuralPronounTag(sent.text, sent.start, scan.quotedRanges)
		}

		// 0. A standalone narration tag immediately beside this quote is more
		// explicit than all continuity and alternation guesses below.
		if scan.spanID >= 0 {
			if adjacent, ok := adjacentSpanSpeakers[scan.spanID]; ok {
				speaker = adjacent
				confidence = "adjacent-tag"
			}
		}

		// 1a/1b. Same-sentence named tag — by verb, then by syntax alone.
		if speaker == "" {
			if named := findNamedTag(scan.unquoted, matchers); named != "" {
				speaker = named
				confidence = "tag"
			}
		}
		if speaker == "" {
			if named := structuralTagSpeaker(sent.text, sent.start, scan.quotedRanges, matchers); named != "" {
				speaker = named
				confidence = "tag"
			}
		}

		// 1c. Same-sentence pronoun tag ("he said"): resolve against POSITIVE
		//     gender evidence first — the fresh narration name, then recent
		//     speakers. A no-evidence fallback to the last-named character
		//     runs only when nobody in the scene matches the pronoun.
		if speaker == "" && p != pronounNone {
			// A narration name only anchors a pronoun while it's fresh — this
			// paragraph or the one before.
			fresh := lastNamedKey != "" && sent.block-lastNamedBlock <= 1
			if fresh && evidence[lastNamedKey].supports(p) {
				speaker = lastNamedKey
				confidence = "tag"
			} else {
				for _, key := range recentSpeakers {
					if key != speakerUnknown && evidence[key].supports(p) {
						speaker = key
						confidence = "tag"
						break
					}
				}
				if speaker == "" {
					// Anyone in the ledger with supporting evidence beats a
					// no-evidence guess.
					best := ""
					bestCount := 0
					tied := false
					keys := make([]string, 0, len(evidence))
					for key := range evidence {
						keys = append(keys, key)
					}
					sort.Strings(keys)
					for _, key := range keys {
						e := evidence[key]
						if !e.supports(p) {
							continue
						}
						switch {
						case e[p] > bestCount:
							best, bestCount, tied = key, e[p], false
						case e[p] == bestCount:
							tied = true
						}
					}
					if tied {
						best = ""
					}
					if best != "" {
						speaker = best
						confidence = "tag"
					} else if fresh && evidence[lastNamedKey].empty() {
						// Cold start: truly no one has evidence yet — the
						// fresh name is the best available guess.
						speaker = lastNamedKey
						confidence = "tag"
					}
				}
			}
		}

		// 1d. Pronoun-tag elimination: in a two-hander, "he said" cannot be
		//     the character the ledger establishes as she — so it is the
		//     other one. Binds only with exactly two castable characters and
		//     a strict contradiction, never on absent evidence.
		if speaker == "" && p != pronounNone {
			excluded := 0
			remaining := ""
			for _, entry := range roster {
				e := evidence[entry.Key]
				contradicts := false
				for _, other := range []pronounIdx{pronounHe, pronounShe, pronounThey} {
					if other != p && e.supports(other) {
						contradicts = true
					}
				}
				if contradicts {
					excluded++
				} else if remaining == "" {
					remaining = entry.Key
				} else {
					remaining = "ambiguous"
				}
			}
			if excluded > 0 && remaining != "" && remaining != "ambiguous" {
				speaker = remaining
				confidence = "tag"
			}
		}

		// 2. Pre-quote tag / action beat: name in the unquoted text before
		//    the quote opens, or in the immediately preceding narration
		//    sentence of the same paragraph.
		if speaker == "" && scan.quoteOpensHere && !scan.startsInsideQuote {
			beat, beatIndex := scan.unquotedBeforeQuote, i
			if strings.TrimSpace(beat) == "" && i > 0 && scans[i-1].kind == "narration" && sentences[i-1].block == sent.block {
				beat, beatIndex = sentences[i-1].text, i-1
			}
			hits := findRosterHits(beat, matchers)
			speaker = namedBeatSpeaker(beat, hits)
			if speaker == "" {
				p := possessiveBeatPronoun(beat)
				if p != pronounNone {
					speaker = previousAddressee(i, sentences, scans, out, matchers)
					if speaker != "" && !evidence[speaker].empty() && !evidence[speaker].supports(p) {
						speaker = ""
					}
				}
				if speaker == "" && len(hits) == 0 {
					if lead := findLeadingPronoun(beat); lead != pronounNone {
						speaker = resolveStandalonePronoun(beatIndex, lead)
					}
				}
			}
			if speaker != "" {
				confidence = "pretag"
			}
		}

		// 3. Quote continuation: the segmenter split inside the quote, or the
		//    speech continued across a paragraph boundary.
		if speaker == "" && scan.startsInsideQuote && lastSpeaker != "" {
			speaker = lastSpeaker
			confidence = "continuation"
			if previous := out[i-1].confidence; previous == "none" || previous == "alternation" {
				confidence = previous
			}
		}

		// 3b. One paragraph, one speaker: further dialogue in a paragraph
		//     whose earlier dialogue already resolved continues that
		//     character.
		if speaker == "" && paraCharSpeaker != "" {
			speaker = paraCharSpeaker
			confidence = "continuation"
		}

		// 6. Unknown.
		if speaker == "" {
			speaker = speakerUnknown
			confidence = "none"
		}

		// A pronoun tag observed alongside a confident resolution feeds the
		// gender ledger (guessed continuations/alternations don't).
		if p != pronounNone && speaker != speakerUnknown &&
			(confidence == "tag" || confidence == "adjacent-tag" || confidence == "pretag") {
			bumpEvidence(speaker, p)
		}

		// Tagged sentences name people in their unquoted parts too —
		// remember them for later pronoun tags.
		if scan.unquoted != "" {
			if hits := findRosterHits(scan.unquoted, matchers); len(hits) > 0 {
				lastNamedKey, lastNamedBlock = hits[len(hits)-1].key, sent.block
			}
		}

		out = append(out, attributedSentence{speaker: speaker, kind: scan.kind, confidence: confidence})

		memory := pastTagRe.MatchString(scan.unquoted)
		if !memory && scan.spanID >= 0 && adjacentSpanMemory[scan.spanID] {
			memory = true
		}
		if !memory && confidence == "pretag" && i > 0 && scans[i-1].kind == "narration" && anchorPluperfectRe.MatchString(sentences[i-1].text) {
			memory = true
		}
		if !memory && prevMemory && sent.block == prevMemoryBlock {
			memory = true
		}
		if !memory && confidence == "continuation" && prevMemory && sent.block-prevMemoryBlock <= 1 {
			memory = true
		}
		if scan.kind != "narration" {
			prevMemory = memory
			prevMemoryBlock = sent.block
		}

		lastSpeaker = speaker
		if speaker != speakerUnknown && speaker != speakerNarrator && !memory {
			paraCharSpeaker = speaker
			if len(recentSpeakers) == 0 || recentSpeakers[0] != speaker {
				next := []string{speaker}
				for _, key := range recentSpeakers {
					if key != speaker {
						next = append(next, key)
					}
				}
				if len(next) > 2 {
					next = next[:2]
				}
				recentSpeakers = next
			}
		}
	}

	// Self-introduction: a quote opening with "This is <name>" names its own
	// speaker — the phone-call convention a reader applies without thinking.
	for i := range out {
		if out[i].kind == "narration" || !scans[i].quoteOpensHere {
			continue
		}
		if tierRank[out[i].confidence] >= tierRank["tag"] {
			continue
		}
		m := selfIntroRe.FindStringSubmatch(sentences[i].text)
		if m == nil {
			continue
		}
		hits := findRosterHits(m[1], matchers)
		same := len(hits) > 0
		for _, h := range hits {
			if h.key != hits[0].key {
				same = false
				break
			}
		}
		if same {
			out[i].speaker = hits[0].key
			out[i].confidence = "tag"
		}
	}

	// Backfill: a tag anywhere in a quote span names the whole span.
	spanSpeaker := map[int]string{}
	spanRank := map[int]int{}
	for i := range out {
		spanID := scans[i].spanID
		if spanID >= 0 && out[i].speaker != speakerUnknown && out[i].speaker != speakerNarrator {
			if rank := tierRank[out[i].confidence]; rank >= tierRank["pretag"] && rank > spanRank[spanID] {
				spanSpeaker[spanID], spanRank[spanID] = out[i].speaker, rank
			}
		}
	}
	for i := range out {
		spanID := scans[i].spanID
		if spanID < 0 || (out[i].speaker != speakerUnknown && out[i].confidence != "alternation") {
			continue
		}
		if speaker, ok := spanSpeaker[spanID]; ok {
			out[i].speaker = speaker
			out[i].confidence = "continuation"
		}
	}

	// One paragraph, one speaker (post-pass): when a paragraph's dialogue
	// resolved to exactly one character, its remaining unknown dialogue joins
	// that character.
	blockStart := 0
	for blockStart < len(out) {
		block := sentences[blockStart].block
		blockEnd := blockStart
		for blockEnd < len(out) && sentences[blockEnd].block == block {
			blockEnd++
		}
		blockSpeakers := map[string]bool{}
		for j := blockStart; j < blockEnd; j++ {
			s := out[j].speaker
			if out[j].kind != "narration" && s != speakerUnknown && s != speakerNarrator {
				blockSpeakers[s] = true
			}
		}
		if len(blockSpeakers) == 1 {
			only := ""
			for key := range blockSpeakers {
				only = key
			}
			for j := blockStart; j < blockEnd; j++ {
				if out[j].kind != "narration" && out[j].speaker == speakerUnknown {
					out[j].speaker = only
					out[j].confidence = "continuation"
				}
			}
		}
		blockStart = blockEnd
	}

	return out, scans, matchers
}

func startsUpper(text string) bool {
	return text != "" && text[0] >= 'A' && text[0] <= 'Z'
}
