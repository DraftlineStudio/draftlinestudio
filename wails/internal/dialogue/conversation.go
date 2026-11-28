package dialogue

import (
	"regexp"
	"sort"
	"strings"
)

// Conversation-state resolution. The cascade above this layer only records
// explicit evidence: tags, beats, pronoun tags with gender support, quote
// continuations. Everything it leaves unknown lands here, where a reader's
// actual method runs: track who is in the scene, who is talking with whom,
// who was just addressed, and resolve each untagged turn against that state.
// A turn the state cannot settle is recorded as ambiguous with its real
// candidates, or unknown — never guessed from the nearest name.

// leadingAddressRe captures a vocative that opens a quote ("Mara, come here").
var leadingAddressRe = regexp.MustCompile(`[\x{201C}"']\s*([\p{Lu}][\w'’]*(?:\s+[\p{Lu}][\w'’]*)?)\s*,`)

// trailingAddressRe captures a vocative that closes a quote — "come here,
// Mara." and equally "come here, Mara," when the quote feeds a tag.
var trailingAddressRe = regexp.MustCompile(`,\s*([\p{Lu}][\w'’]*(?:\s+[\p{Lu}][\w'’]*)?)\s*[,.!?…]*\s*[\x{201D}"']`)

// exitBeatRe matches a narration beat that takes its subject out of the
// conversation ("Mara walked out.", "Quill left the room.").
var exitBeatRe = regexp.MustCompile(`(?i)\b(?:walked out|walked away|left the room|left the house|stepped out|stepped outside|was gone|were gone|drove off|drove away|hung up|walked off)\b`)

type convTurn struct {
	block   int
	first   int // first sentence index
	last    int // last sentence index
	speaker string
	memory  bool
	address map[string]bool // roster keys addressed inside this turn's quotes
}

// uniqueKey returns the single roster key the hits agree on, or "".
func uniqueKey(hits []rosterHit) string {
	if len(hits) == 0 {
		return ""
	}
	for _, h := range hits {
		if h.key != hits[0].key {
			return ""
		}
	}
	return hits[0].key
}

// addressedKeys finds roster characters spoken TO inside a sentence's quotes.
func addressedKeys(text string, matchers []matcher) map[string]bool {
	keys := map[string]bool{}
	for _, re := range []*regexp.Regexp{leadingAddressRe, trailingAddressRe} {
		for _, m := range re.FindAllStringSubmatch(text, -1) {
			if key := uniqueKey(findRosterHits(m[1], matchers)); key != "" {
				keys[key] = true
			}
		}
	}
	return keys
}

// resolveConversation fills the cascade's unknowns from conversation state.
// presentAt is the fact ledger's scene truth: for each sentence index, the
// roster keys present in the live scene so far. When nil the resolver falls
// back to its own light narration reading (standalone and Read Aloud use).
func resolveConversation(out []attributedSentence, sentences []sentence, scans []quoteScan, matchers []matcher, roster []RosterEntry, presentAt [][]string) {
	displayName := map[string]string{}
	for _, entry := range roster {
		displayName[entry.Key] = entry.Name
	}
	nameOf := func(key string) string {
		if name := displayName[key]; name != "" {
			return name
		}
		return key
	}
	nameList := func(keys []string) string {
		names := make([]string, len(keys))
		for i, key := range keys {
			names[i] = nameOf(key)
		}
		return strings.Join(names, ", ")
	}
	participants := map[string]bool{}
	present := map[string]bool{}
	var lastResolved *convTurn
	lastAddressee := ""
	prevTurnResolved := false

	reset := func() {
		participants = map[string]bool{}
		present = map[string]bool{}
		lastResolved = nil
		lastAddressee = ""
		prevTurnResolved = false
	}

	// Assemble turns per paragraph while walking narration for presence.
	var turns []convTurn
	turnOf := -1

	for i := range sentences {
		if sceneSeparatorRe.MatchString(sentences[i].text) {
			turns = append(turns, convTurn{block: -1, first: i, last: i})
			turnOf = -1
			continue
		}
		if out[i].kind == "narration" {
			turnOf = -1
			continue
		}
		if turnOf >= 0 && turns[turnOf].block == sentences[i].block {
			turns[turnOf].last = i
			continue
		}
		turns = append(turns, convTurn{block: sentences[i].block, first: i, last: i})
		turnOf = len(turns) - 1
	}

	// Resolve turns in order, consuming the narration between them.
	cursor := 0
	consumeNarration := func(upto int) {
		if presentAt != nil {
			// The fact ledger owns scene truth: adopt its present set as of
			// the turn ahead, pruning conversation state it contradicts.
			if upto > 0 && upto <= len(presentAt) {
				present = map[string]bool{}
				for _, key := range presentAt[upto-1] {
					present[key] = true
				}
				for key := range participants {
					if !present[key] {
						delete(participants, key)
					}
				}
			}
			cursor = upto
			return
		}
		for ; cursor < upto; cursor++ {
			i := cursor
			if out[i].kind != "narration" || sceneSeparatorRe.MatchString(sentences[i].text) {
				continue
			}
			text := sentences[i].text
			exiting := exitBeatRe.MatchString(text)
			for _, key := range liveNarrationKeys(text, matchers) {
				if exiting {
					delete(present, key)
					delete(participants, key)
				} else {
					present[key] = true
				}
			}
		}
	}

	for t := range turns {
		turn := &turns[t]
		if turn.block == -1 { // scene separator
			consumeNarration(turn.first)
			cursor = turn.last + 1
			reset()
			continue
		}
		consumeNarration(turn.first)
		cursor = turn.last + 1

		// The turn's explicit reading from the cascade, plus its vocatives
		// and whether it is remembered speech.
		turn.address = map[string]bool{}
		for i := turn.first; i <= turn.last; i++ {
			if out[i].kind == "narration" {
				continue
			}
			for key := range addressedKeys(sentences[i].text, matchers) {
				turn.address[key] = true
			}
			if pastTagRe.MatchString(scans[i].unquoted) {
				turn.memory = true
			}
			if out[i].speaker != speakerUnknown && out[i].speaker != speakerNarrator {
				if turn.speaker == "" || tierRank[out[i].confidence] > tierRank[turnTier(out, turn)] {
					turn.speaker = out[i].speaker
				}
			}
		}
		if turn.first > 0 && out[turn.first-1].kind == "narration" &&
			sentences[turn.first-1].block == turn.block && anchorPluperfectRe.MatchString(sentences[turn.first-1].text) {
			turn.memory = true
		}
		if turn.memory {
			prevTurnResolved = false
			continue
		}

		if turn.speaker != "" {
			// Explicitly resolved: update conversation state. A speaker who
			// keeps talking keeps talking to the same person — the standing
			// addressee survives same-speaker continuation.
			participants[turn.speaker] = true
			present[turn.speaker] = true
			newAddressee := ""
			for key := range turn.address {
				if key != turn.speaker {
					newAddressee = key
					participants[key] = true
					present[key] = true
					break
				}
			}
			if newAddressee == "" && lastResolved != nil && lastResolved.speaker != turn.speaker {
				newAddressee = lastResolved.speaker
			}
			if newAddressee != "" {
				lastAddressee = newAddressee
			} else if lastResolved == nil || lastResolved.speaker != turn.speaker || lastAddressee == turn.speaker {
				lastAddressee = ""
			}
			lastResolved = turn
			prevTurnResolved = true
			continue
		}

		// Untagged turn: resolve from state. Inference needs a live anchor —
		// the immediately preceding dialogue turn resolved, recently.
		resolved := ""
		rule := ""
		var evidence []string
		var candidates []string
		if prevTurnResolved && lastResolved != nil && turn.block-lastResolved.block <= 6 {
			switch {
			case lastAddressee != "" && lastAddressee != lastResolved.speaker && !turn.address[lastAddressee]:
				// The previous turn addressed someone; this is their reply.
				resolved = lastAddressee
				rule = "directed_reply"
				evidence = []string{
					nameOf(lastResolved.speaker) + " spoke the previous turn",
					nameOf(lastResolved.speaker) + " addressed " + nameOf(lastAddressee),
					"this line answers that turn",
				}
			default:
				pool := map[string]bool{}
				for key := range participants {
					pool[key] = true
				}
				for key := range present {
					pool[key] = true
				}
				delete(pool, lastResolved.speaker)
				for key := range turn.address {
					delete(pool, key)
				}
				inScene := make([]string, 0, len(pool)+1)
				for key := range pool {
					inScene = append(inScene, key)
				}
				sort.Strings(inScene)
				switch {
				case len(pool) == 1:
					resolved = inScene[0]
					rule = "two_person_response"
					evidence = []string{
						nameList(append(append([]string{}, inScene...), lastResolved.speaker)) + " are in the exchange",
						nameOf(lastResolved.speaker) + " spoke the previous turn",
						nameOf(resolved) + " is the remaining respondent",
					}
				case len(pool) >= 2:
					candidates = inScene
					rule = "multiple_possible_respondents"
					evidence = []string{
						nameList(candidates) + " are present and did not just speak",
						nameOf(lastResolved.speaker) + " spoke the previous turn",
						"more than one plausible respondent remains",
					}
				}
			}
		}

		switch {
		case resolved != "":
			for i := turn.first; i <= turn.last; i++ {
				if out[i].kind != "narration" && out[i].speaker == speakerUnknown {
					out[i].speaker = resolved
					out[i].confidence = "inferred"
					out[i].rule = rule
					out[i].evidence = evidence
				}
			}
			turn.speaker = resolved
			participants[resolved] = true
			present[resolved] = true
			if lastResolved != nil && lastResolved.speaker != resolved {
				lastAddressee = lastResolved.speaker
			}
			lastResolved = turn
			prevTurnResolved = true
		case len(candidates) >= 2:
			for i := turn.first; i <= turn.last; i++ {
				if out[i].kind != "narration" && out[i].speaker == speakerUnknown {
					out[i].confidence = "ambiguous"
					out[i].candidates = append([]string(nil), candidates...)
					out[i].rule = rule
					out[i].evidence = evidence
				}
			}
			prevTurnResolved = false
		default:
			prevTurnResolved = false
		}
	}
}

// turnTier is the strongest tier among a turn's dialogue sentences.
func turnTier(out []attributedSentence, turn *convTurn) string {
	best := "none"
	for i := turn.first; i <= turn.last; i++ {
		if out[i].kind == "narration" {
			continue
		}
		if tierRank[out[i].confidence] > tierRank[best] {
			best = out[i].confidence
		}
	}
	return best
}

// subjectGapRe joins conjoined or accompanied leading subjects ("Mara and
// Quill stepped…", "Mara entered with Quill…").
var subjectGapRe = regexp.MustCompile(`^(?:[\s,]*(?:and\s+|with\s+)?|\s+\w+(?:\s+\w+)?\s+with\s+)$`)

// leadingSubjects returns the roster keys forming a narration sentence's
// leading (possibly conjoined) subject.
func leadingSubjects(text string, matchers []matcher) []string {
	hits := findRosterHits(text, matchers)
	sort.Slice(hits, func(a, b int) bool { return hits[a].index < hits[b].index })
	var keys []string
	seen := map[string]bool{}
	end := 0
	for _, h := range hits {
		// Overlapping aliases of split roster entries can start inside an
		// already-consumed hit; they are the same prose, not a new subject.
		if h.index < end && h.index != 0 {
			continue
		}
		if h.index == 0 || (len(keys) > 0 && subjectGapRe.MatchString(text[end:h.index])) {
			if !seen[h.key] {
				keys = append(keys, h.key)
				seen[h.key] = true
			}
			if h.index+h.length > end {
				end = h.index + h.length
			}
			continue
		}
		break
	}
	return keys
}

// discussionMarkerRe marks a mention as someone talked ABOUT, not someone in
// the room ("they had been talking about Josie").
var discussionMarkerRe = regexp.MustCompile(`(?i)(?:\babout|\bof|\bregarding|\bconcerning)\s+$`)

// rememberedAfterRe catches a mention whose clause continues in remembered
// or conditional time ("Marsh had walked in", "Pike would return").
var rememberedAfterRe = regexp.MustCompile(`^\s+(?:\w+\s+)?(?:had|would)\b`)

// liveNarrationKeys returns the roster keys a narration sentence places in
// the live scene: acting subjects and interaction objects, but never people
// merely discussed, possessives, or subjects in remembered time.
func liveNarrationKeys(text string, matchers []matcher) []string {
	var keys []string
	seen := map[string]bool{}
	for _, h := range findRosterHits(text, matchers) {
		if seen[h.key] {
			continue
		}
		after := text[h.index+h.length:]
		if strings.HasPrefix(after, "'s") || strings.HasPrefix(after, "\u2019s") {
			continue
		}
		if rememberedAfterRe.MatchString(after) {
			continue
		}
		if discussionMarkerRe.MatchString(text[:h.index]) {
			continue
		}
		seen[h.key] = true
		keys = append(keys, h.key)
	}
	return keys
}
