package plotwalk

import "draftline/internal/types"

// The scene and speech producers. Speech facts come straight from the
// dialogue attributor's per-sentence reading; weak tiers and unknowns become
// speech.unattributed so the ambiguity reaches the writer instead of being
// rounded up to a guess.

// weakTiers are attribution tiers that record conversational guesswork
// rather than textual evidence.
var weakTiers = map[string]bool{"alternation": true, "none": true}

func sceneFacts(ctx *chapterContext) []types.Fact {
	var facts []types.Fact
	for i, sent := range ctx.sents {
		if i > 0 && ctx.scene[i] != ctx.scene[i-1] {
			facts = append(facts, ctx.fact("scene.break", i, sent.Start, sent.End, nil, "", "", "scene-marker", 1))
		}
	}
	return facts
}

func speechFacts(ctx *chapterContext) []types.Fact {
	var facts []types.Fact
	for i, sent := range ctx.sents {
		if sent.Kind == "narration" || len(sent.QuotedRanges) == 0 {
			continue
		}
		start, end := sent.QuotedRanges[0][0], sent.QuotedRanges[len(sent.QuotedRanges)-1][1]
		speaker := sent.Speaker
		if speaker == "" || speaker == "narrator" {
			speaker = "unknown"
		}
		object := ""
		if ctx.recalled[i] {
			object = "recalled"
		}
		if speaker == "unknown" || weakTiers[sent.Tier] {
			var subjects []string
			if speaker != "unknown" {
				subjects = []string{speaker}
			}
			facts = append(facts, ctx.fact("speech.unattributed", i, start, end, subjects, object, sent.Tier, "attribution:"+sent.Tier, sent.Confidence))
			continue
		}
		ctx.speakerOf[i] = speaker
		ctx.tierOf[i] = sent.Tier
		facts = append(facts, ctx.fact("speech.line", i, start, end, []string{speaker}, object, sent.Tier, "attribution:"+sent.Tier, sent.Confidence))
	}
	return facts
}
