package plotwalk

import (
	"strings"

	"draftline/internal/types"
)

// The knowledge producer: who knows, learns, believes, or shares what. A
// sentence-local, conservative port of the evidence extractor's knowledge
// cues: the actor must be named outside quotation before the cue in the same
// sentence, or be the attributed speaker of a first-person claim. No actor,
// no fact.

func knowledgeFacts(ctx *chapterContext) []types.Fact {
	var facts []types.Fact
	for i, sent := range ctx.sents {
		facts = append(facts, narrationKnowledge(ctx, i, sent.Text)...)
		facts = append(facts, spokenKnowledge(ctx, i)...)
	}
	return facts
}

func narrationKnowledge(ctx *chapterContext, sentIdx int, text string) []types.Fact {
	var facts []types.Fact
	emit := func(cue []int, state string) {
		if ctx.quoted(sentIdx, cue[0], cue[1]) {
			return
		}
		actor := ""
		for _, mention := range ctx.mentions[sentIdx] {
			if mention.End <= cue[0] && !ctx.quoted(sentIdx, mention.Start, mention.End) {
				actor = mention.Key
			}
		}
		if actor == "" {
			return
		}
		if negationBeforeRe.MatchString(text[:cue[0]]) {
			state = negatedState(state)
			if state == "" {
				return
			}
		}
		sent := ctx.sents[sentIdx]
		facts = append(facts, ctx.fact("knowledge."+state, sentIdx, sent.Start+cue[0], sent.Start+cue[1],
			[]string{actor}, concept(text, cue[1]), "", "lexicon:knowledge", .7))
	}

	if cue := knowledgeLearnRe.FindStringIndex(text); cue != nil {
		emit(cue, "learned")
	}
	if cue := knowledgeKnowRe.FindStringIndex(text); cue != nil {
		emit(cue, knowStateFor(text[cue[0]:cue[1]]))
	}
	if cue := knowledgeShareRe.FindStringIndex(text); cue != nil {
		state := "shared"
		if strings.HasPrefix(strings.ToLower(text[cue[0]:cue[1]]), "withh") {
			state = "withheld"
		}
		emit(cue, state)
	}
	return facts
}

// spokenKnowledge reads "I know…" / "I learned…" inside attributed dialogue.
func spokenKnowledge(ctx *chapterContext, sentIdx int) []types.Fact {
	speaker, ok := ctx.speakerOf[sentIdx]
	if !ok || !bindingTiers[ctx.tierOf[sentIdx]] {
		return nil
	}
	sent := ctx.sents[sentIdx]
	var facts []types.Fact
	for _, quote := range sent.QuotedRanges {
		quoted := ctx.input.Text[quote[0]:quote[1]]
		state, cue := "", []int(nil)
		if loc := knowledgeKnowRe.FindStringIndex(quoted); loc != nil {
			state, cue = knowStateFor(quoted[loc[0]:loc[1]]), loc
		} else if loc := knowledgeLearnRe.FindStringIndex(quoted); loc != nil {
			state, cue = "learned", loc
		}
		if cue == nil || !firstPersonNear(quoted, cue[0]) {
			continue
		}
		if negationBeforeRe.MatchString(quoted[:cue[0]]) {
			state = negatedState(state)
			if state == "" {
				continue
			}
		}
		facts = append(facts, ctx.fact("knowledge."+state, sentIdx, quote[0]+cue[0], quote[0]+cue[1],
			[]string{speaker}, concept(quoted, cue[1]), "first-person", "lexicon:knowledge", .7))
	}
	return facts
}

func knowStateFor(cue string) string {
	lower := strings.ToLower(cue)
	switch {
	case strings.HasPrefix(lower, "believe"):
		return "believes"
	case strings.HasPrefix(lower, "suspect"):
		return "suspects"
	default:
		return "knows"
	}
}

func negatedState(state string) string {
	switch state {
	case "knows", "learned":
		return "does_not_know"
	case "believes":
		return "does_not_believe"
	case "suspects":
		return "does_not_suspect"
	case "shared":
		return "withheld"
	}
	return ""
}

// concept is the clause after the cue, trimmed to a comparable stub.
func concept(text string, from int) string {
	rest := strings.TrimSpace(text[from:])
	if cut := strings.IndexAny(rest, ".!?;"); cut >= 0 {
		rest = rest[:cut]
	}
	rest = strings.Trim(rest, " ,—–-")
	if runes := []rune(rest); len(runes) > 80 {
		rest = string(runes[:80])
	}
	return rest
}
