package plotwalk

import "draftline/internal/types"

// The scene and speech producers. Speech facts come straight from the
// dialogue attributor's per-sentence reading; weak tiers and unknowns become
// speech.unattributed so the ambiguity reaches the writer instead of being
// rounded up to a guess.

// weakTiers are attribution tiers that record conversational guesswork
// rather than textual evidence.
var weakTiers = map[string]bool{"alternation": true, "ambiguous": true, "none": true}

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
	type unresolvedQuote struct {
		sentence, start, end  int
		speaker, object, tier string
		confidence            float64
		candidates            []string
		rule                  string
		evidence              []string
	}
	var unresolved []unresolvedQuote
	bySpan := map[int]int{}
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
			if index, found := bySpan[sent.QuoteSpan]; found {
				quote := &unresolved[index]
				quote.end = end
				if quote.speaker != speaker {
					quote.speaker, quote.tier, quote.confidence = "unknown", "none", 0
				}
			} else {
				bySpan[sent.QuoteSpan] = len(unresolved)
				unresolved = append(unresolved, unresolvedQuote{i, start, end, speaker, object, sent.Tier, sent.Confidence, sent.Candidates, sent.Rule, sent.Evidence})
			}
			continue
		}
		ctx.speakerOf[i] = speaker
		ctx.tierOf[i] = sent.Tier
		fact := ctx.fact("speech.line", i, start, end, []string{speaker}, object, sent.Tier, "attribution:"+sent.Tier, sent.Confidence)
		fact.Rule = sent.Rule
		fact.Evidence = sent.Evidence
		facts = append(facts, fact)
	}
	for _, quote := range unresolved {
		var subjects []string
		if quote.speaker != "unknown" {
			subjects = []string{quote.speaker}
		} else if quote.tier == "ambiguous" {
			subjects = append(subjects, quote.candidates...)
		}
		fact := ctx.fact("speech.unattributed", quote.sentence, quote.start, quote.end, subjects,
			quote.object, quote.tier, "attribution:"+quote.tier, quote.confidence)
		fact.Rule = quote.rule
		fact.Evidence = quote.evidence
		facts = append(facts, fact)
	}
	return facts
}
