package plotwalk

import (
	"strings"

	"draftline/internal/types"
)

// The attribute producer: physical claims about one character — age, eye and
// hair color, handedness, injuries. A narration claim binds only when the
// sentence names exactly one character (the continuity precedent); a
// first-person claim in dialogue binds to the attributed speaker, and only
// through evidence-backed tiers, never a conversational guess.

// bindingTiers are attribution tiers trusted to carry a first-person claim.
var bindingTiers = map[string]bool{"tag": true, "adjacent-tag": true, "pretag": true}

func attributeFacts(ctx *chapterContext) []types.Fact {
	var facts []types.Fact
	for i, sent := range ctx.sents {
		facts = append(facts, narrationAttributes(ctx, i, sent.Text)...)
		facts = append(facts, firstPersonAttributes(ctx, i)...)
	}
	return facts
}

func narrationAttributes(ctx *chapterContext, sentIdx int, text string) []types.Fact {
	subject := soloUnquotedMention(ctx, sentIdx)
	if subject == "" {
		return nil
	}
	var facts []types.Fact
	claim := func(start, end int, object, qualifier string, confidence float64) {
		if ctx.quoted(sentIdx, start, end) {
			return
		}
		sent := ctx.sents[sentIdx]
		facts = append(facts, ctx.fact("attr.claim", sentIdx, sent.Start+start, sent.Start+end,
			[]string{subject}, object, qualifier, "lexicon:attribute", confidence))
	}

	if match := ageRe.FindStringSubmatchIndex(text); match != nil {
		claim(match[0], match[1], text[match[2]:match[3]]+" years old", "age", .9)
	}
	lower := strings.ToLower(text)
	if match := colorRe.FindStringIndex(text); match != nil {
		color := strings.ToLower(text[match[0]:match[1]])
		if strings.Contains(lower, "eye") {
			claim(match[0], match[1], color, "eye-color", .8)
		} else if strings.Contains(lower, "hair") {
			claim(match[0], match[1], color, "hair-color", .8)
		}
	}
	if match := handednessRe.FindStringSubmatchIndex(text); match != nil {
		claim(match[0], match[1], strings.ToLower(text[match[2]:match[3]])+"-handed", "handedness", .9)
	}
	if cue := injuryCueRe.FindStringIndex(text); cue != nil {
		if part := bodyPartRe.FindStringSubmatchIndex(text); part != nil {
			claim(part[0], part[1], strings.ToLower(strings.Join(strings.Fields(text[part[0]:part[1]]), " ")), "injury", .75)
		}
	}
	return facts
}

// firstPersonAttributes reads claims a speaker makes about themself inside
// their own attributed dialogue.
func firstPersonAttributes(ctx *chapterContext, sentIdx int) []types.Fact {
	speaker, ok := ctx.speakerOf[sentIdx]
	if !ok || !bindingTiers[ctx.tierOf[sentIdx]] {
		return nil
	}
	sent := ctx.sents[sentIdx]
	var facts []types.Fact
	for _, quote := range sent.QuotedRanges {
		quoted := ctx.input.Text[quote[0]:quote[1]]
		if match := firstPersonAgeRe.FindStringSubmatchIndex(quoted); match != nil {
			if !ageUnitAfterRe.MatchString(quoted[match[1]:]) {
				// "I was 25" claims a past age, not a current one.
				qualifier := "age"
				if strings.TrimSpace(strings.ToLower(quoted[match[2]:match[3]])) == "was" {
					qualifier = "age-past"
				}
				facts = append(facts, ctx.fact("attr.claim", sentIdx, quote[0]+match[0], quote[0]+match[1],
					[]string{speaker}, quoted[match[4]:match[5]]+" years old", qualifier, "first-person:"+ctx.tierOf[sentIdx], .8))
			}
		}
		if cue := injuryCueRe.FindStringIndex(quoted); cue != nil && firstPersonNear(quoted, cue[0]) {
			if part := bodyPartRe.FindStringSubmatchIndex(quoted); part != nil {
				facts = append(facts, ctx.fact("attr.claim", sentIdx, quote[0]+part[0], quote[0]+part[1],
					[]string{speaker}, strings.ToLower(strings.Join(strings.Fields(quoted[part[0]:part[1]]), " ")), "injury", "first-person:"+ctx.tierOf[sentIdx], .7))
			}
		}
	}
	return facts
}

// firstPersonNear reports whether an injury cue reads as a claim about the
// speaker: an I/my/me within the few words before the cue.
func firstPersonNear(text string, cueStart int) bool {
	words := tokenizeWords(text[:cueStart])
	from := len(words) - 4
	if from < 0 {
		from = 0
	}
	for _, token := range words[from:] {
		switch token.lower {
		case "i", "i'm", "i’m", "my", "me", "i've", "i’ve":
			return true
		}
	}
	return false
}

// soloUnquotedMention returns the roster key when exactly one character is
// named outside quotation in the sentence, otherwise "".
func soloUnquotedMention(ctx *chapterContext, sentIdx int) string {
	key := ""
	for _, mention := range ctx.mentions[sentIdx] {
		if ctx.quoted(sentIdx, mention.Start, mention.End) {
			continue
		}
		if key != "" && mention.Key != key {
			return ""
		}
		key = mention.Key
	}
	return key
}
