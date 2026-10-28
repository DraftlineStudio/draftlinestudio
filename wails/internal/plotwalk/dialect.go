package plotwalk

import (
	"strings"

	"draftline/internal/styleinspect"
	"draftline/internal/types"
)

// The dialect producer: regional vocabulary located anywhere in the prose,
// from the same bundled dictionary the style layer uses (embedded exactly
// once, over there). Inside attributed dialogue the speaker is the subject —
// a character's regional vocabulary is their voice, and per-character
// baselines are what the dialect-canon inspection is built from. The
// ambiguity gate matches the style rule: entries with everyday non-regional
// senses stay out.

type dialectForm struct {
	entry  styleinspect.RegionalEntry
	tokens []string
}

var dialectIndex = buildDialectIndex()

func buildDialectIndex() map[string][]dialectForm {
	index := map[string][]dialectForm{}
	for _, entry := range styleinspect.RegionalEntries() {
		if entry.Ambiguity != "low" {
			continue
		}
		for _, form := range entry.Forms {
			tokens := strings.Fields(strings.ToLower(form))
			if len(tokens) == 0 {
				continue
			}
			index[tokens[0]] = append(index[tokens[0]], dialectForm{entry: entry, tokens: tokens})
		}
	}
	return index
}

func dialectFacts(ctx *chapterContext) []types.Fact {
	if len(dialectIndex) == 0 {
		return nil
	}
	var facts []types.Fact
	for i, sent := range ctx.sents {
		tokens := tokenizeWords(sent.Text)
		for t, token := range tokens {
			for _, form := range dialectIndex[token.lower] {
				if t+len(form.tokens) > len(tokens) {
					continue
				}
				matched := true
				for offset, formToken := range form.tokens {
					if tokens[t+offset].lower != formToken {
						matched = false
						break
					}
				}
				if !matched {
					continue
				}
				start, end := token.start, tokens[t+len(form.tokens)-1].end
				var subjects []string
				qualifier := strings.Join(form.entry.Regions, "; ")
				if ctx.quoted(i, start, end) {
					if speaker, ok := ctx.speakerOf[i]; ok {
						subjects = []string{speaker}
					}
				}
				facts = append(facts, ctx.fact("dialect.marker", i, sent.Start+start, sent.Start+end,
					subjects, sent.Text[start:end], qualifier, "lexicon:regional", .9))
				break
			}
		}
	}
	return facts
}
