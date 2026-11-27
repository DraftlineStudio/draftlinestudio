package plotwalk

import (
	"strings"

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
		enterCue := [2]int{-1, -1}
		exitCue := [2]int{-1, -1}
		if isNarration {
			if loc := transitionCueRe.FindStringIndex(sent.Text); loc != nil && !transitiveObjectCue(sent.Text, loc) {
				enterCue = [2]int{loc[0], loc[1]}
			}
			if loc := exitCueRe.FindStringIndex(sent.Text); loc != nil {
				exitCue = [2]int{loc[0], loc[1]}
			}
		}

		perSentence := map[string]bool{}
		for _, mention := range ctx.mentions[i] {
			if ctx.quoted(i, mention.Start, mention.End) || perSentence[mention.Key] {
				continue
			}
			perSentence[mention.Key] = true
			start, end := sent.Start+mention.Start, sent.Start+mention.End
			possessive := strings.HasPrefix(sent.Text[mention.End:], "'s") || strings.HasPrefix(sent.Text[mention.End:], "’s")

			// A subject in remembered time ("Marsh had walked in years
			// before") moves nobody through the live scene.
			remembered := pluperfectAfterMention(sent.Text, mention.End)
			switch {
			case enterCue[0] >= 0 && mention.End <= enterCue[0] && !possessive && !remembered:
				facts = append(facts, ctx.fact("presence.enter", i, start, end, []string{mention.Key}, "", "", "lexicon:transition", .85))
				seen[mention.Key] = true
			case exitCue[0] >= 0 && mention.End <= exitCue[0] && !possessive && !remembered:
				facts = append(facts, ctx.fact("presence.exit", i, start, end, []string{mention.Key}, "", "", "lexicon:exit", .8))
				delete(seen, mention.Key)
			case !seen[mention.Key]:
				qualifier := "named"
				confidence := .9
				if possessive {
					qualifier = "possessive"
					confidence = .6
				}
				facts = append(facts, ctx.fact("presence.mention", i, start, end, []string{mention.Key}, "", qualifier, "roster", confidence))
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
