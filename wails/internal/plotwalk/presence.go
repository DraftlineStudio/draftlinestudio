package plotwalk

import (
	"regexp"
	"strings"

	"draftline/internal/dialogue"
	"draftline/internal/types"
)

// The presence producer: who is on the page in each scene. Entrances and
// exits need an explicit movement cue with the name in subject position
// (before the cue); everything else is a mention. A name inside quotation is
// someone being talked about, never presence; a possessive ("Mara's coat")
// is presence only at reduced confidence. The present set resets at scene
// breaks by construction — facts are per scene, no decay fact is emitted.

func presenceFacts(ctx *chapterContext) []types.Fact {
	var facts []types.Fact
	seen := map[string]bool{} // key → already present this scene
	scene := 0
	for i, sent := range ctx.sents {
		if ctx.scene[i] != scene {
			scene = ctx.scene[i]
			seen = map[string]bool{}
		}

		isNarration := sent.Kind == "narration"
		enterCue, exitCue := sentenceCues(sent.Text, isNarration)

		perSentence := map[string]bool{}
		for _, mention := range ctx.mentions[i] {
			if ctx.quoted(i, mention.Start, mention.End) || perSentence[mention.Key] {
				continue
			}
			perSentence[mention.Key] = true
			start, end := sent.Start+mention.Start, sent.Start+mention.End
			switch decidePresence(sent.Text, mention, enterCue, exitCue, seen[mention.Key]) {
			case presenceEnter:
				facts = append(facts, ctx.fact("presence.enter", i, start, end, []string{mention.Key}, "", "", "lexicon:transition", .85))
				seen[mention.Key] = true
			case presenceExit:
				facts = append(facts, ctx.fact("presence.exit", i, start, end, []string{mention.Key}, "", "", "lexicon:exit", .8))
				delete(seen, mention.Key)
			case presenceMentionNamed:
				facts = append(facts, ctx.fact("presence.mention", i, start, end, []string{mention.Key}, "", "named", "roster", .9))
				seen[mention.Key] = true
			case presenceMentionPossessive:
				facts = append(facts, ctx.fact("presence.mention", i, start, end, []string{mention.Key}, "", "possessive", "roster", .6))
				seen[mention.Key] = true
			}
		}

		// A character who speaks is on the page even if narration never
		// named them in this scene.
		if speaker, ok := ctx.speakerOf[i]; ok && !seen[speaker] && !ctx.recalled[i] {
			facts = append(facts, ctx.fact("presence.mention", i, sent.Start, sent.End, []string{speaker}, "", "speaker", "attribution:"+ctx.tierOf[i], .8))
			seen[speaker] = true
		}
	}
	return facts
}

// pluperfectAfterMention reports whether a mention's clause continues in
// remembered or conditional time ("Marsh had walked in", "Pike would return").
func pluperfectAfterMention(text string, after int) bool {
	words := strings.Fields(text[after:])
	for i, word := range words {
		if i >= 2 {
			break
		}
		switch strings.ToLower(strings.Trim(word, ".,;:!?\u2019'")) {
		case "had", "would":
			return true
		}
	}
	return false
}

// transitiveObjectCue rejects return/join cues aimed at an object rather
// than the scene: "returned her calls" moves nobody into the room.
func transitiveObjectCue(text string, cue []int) bool {
	verb := strings.ToLower(text[cue[0]:cue[1]])
	if !strings.HasPrefix(verb, "return") && !strings.HasPrefix(verb, "join") {
		return false
	}
	words := strings.Fields(text[cue[1]:])
	if len(words) == 0 {
		return false
	}
	switch strings.ToLower(strings.Trim(words[0], ".,;:!?")) {
	case "his", "her", "their", "my", "your":
		return true
	}
	return false
}

// presenceDecision is the shared narration-presence reading used by both the
// stored facts and the attribution timeline, so the engine has exactly one
// notion of who is in the scene.
type presenceDecision int

const (
	presenceNone presenceDecision = iota
	presenceEnter
	presenceExit
	presenceMentionNamed
	presenceMentionPossessive
)

// decidePresence classifies one narration mention against its sentence.
func decidePresence(text string, mention dialogue.Mention, enterCue, exitCue [2]int, alreadySeen bool) presenceDecision {
	possessive := strings.HasPrefix(text[mention.End:], "'s") || strings.HasPrefix(text[mention.End:], "’s")
	remembered := pluperfectAfterMention(text, mention.End)
	switch {
	case enterCue[0] >= 0 && mention.End <= enterCue[0] && !possessive && !remembered:
		return presenceEnter
	case exitCue[0] >= 0 && mention.End <= exitCue[0] && !possessive && !remembered:
		return presenceExit
	case !alreadySeen && possessive:
		return presenceMentionPossessive
	case !alreadySeen:
		return presenceMentionNamed
	}
	return presenceNone
}

// sentenceCues finds the enter and exit movement cues of a narration sentence.
func sentenceCues(text string, isNarration bool) (enterCue, exitCue [2]int) {
	enterCue, exitCue = [2]int{-1, -1}, [2]int{-1, -1}
	if !isNarration {
		return
	}
	if loc := transitionCueRe.FindStringIndex(text); loc != nil && !transitiveObjectCue(text, loc) {
		enterCue = [2]int{loc[0], loc[1]}
	}
	if loc := exitCueRe.FindStringIndex(text); loc != nil {
		exitCue = [2]int{loc[0], loc[1]}
	}
	return
}

// NarrationPresenceTimeline walks a chapter's preliminary attribution and
// returns, per sentence, the roster keys present in the live scene so far:
// narration movement and mentions plus explicitly attributed speakers. This
// is the scene truth the conversation resolver consumes.
func NarrationPresenceTimeline(sents []dialogue.SentenceResult, roster []dialogue.RosterEntry) [][]string {
	finder := dialogue.NewMentionFinder(roster)
	timeline := make([][]string, len(sents))
	// lastActive decays presence: a chapter that interleaves scenes without
	// separators must not keep everyone live forever. Someone who has not
	// acted or spoken within presenceDecayBlocks paragraphs has left the
	// live exchange even if no exit was written.
	const presenceDecayBlocks = 12
	lastActive := map[string]int{}
	snapshot := func(block int) []string {
		keys := make([]string, 0, len(lastActive))
		for key, active := range lastActive {
			if block-active <= presenceDecayBlocks {
				keys = append(keys, key)
			}
		}
		return keys
	}
	quotedAt := func(sent dialogue.SentenceResult, start, end int) bool {
		for _, r := range sent.QuotedRanges {
			if sent.Start+start >= r[0] && sent.Start+end <= r[1] {
				return true
			}
		}
		return false
	}
	for i, sent := range sents {
		if dialogue.IsSceneSeparator(sent.Text) {
			lastActive = map[string]int{}
			timeline[i] = snapshot(sent.Block)
			continue
		}
		isNarration := sent.Kind == "narration"
		enterCue, exitCue := sentenceCues(sent.Text, isNarration)
		actors := map[string]bool{}
		if isNarration {
			for _, key := range finder.LeadingSubjects(sent.Text) {
				actors[key] = true
			}
		}
		for _, mention := range finder.Find(sent.Text) {
			if quotedAt(sent, mention.Start, mention.End) {
				continue
			}
			_, seen := lastActive[mention.Key]
			switch decidePresence(sent.Text, mention, enterCue, exitCue, seen) {
			case presenceEnter:
				lastActive[mention.Key] = sent.Block
			case presenceExit:
				delete(lastActive, mention.Key)
			case presenceMentionNamed, presenceNone:
				// Acting subjects and interaction objects are in the scene;
				// someone merely discussed ("talking about Josie") and a
				// subject in remembered time ("Marsh had walked in") are not.
				if pluperfectAfterMention(sent.Text, mention.End) {
					break
				}
				if !actors[mention.Key] && discussedMentionRe.MatchString(sent.Text[:mention.Start]) {
					break
				}
				lastActive[mention.Key] = sent.Block
			}
		}
		if timelineBindingTiers[sent.Tier] && sent.Speaker != "" && sent.Speaker != "unknown" && sent.Speaker != "narrator" {
			lastActive[sent.Speaker] = sent.Block
		}
		timeline[i] = snapshot(sent.Block)
	}
	return timeline
}

// timelineBindingTiers mirrors the ledger's binding set for speaker credit.
var timelineBindingTiers = map[string]bool{"tag": true, "adjacent-tag": true, "pretag": true, "inferred": true}

// discussedMentionRe marks a mention as someone talked about, not present.
var discussedMentionRe = regexp.MustCompile(`(?i)(?:\babout|\bof|\bregarding|\bconcerning)\s+$`)
