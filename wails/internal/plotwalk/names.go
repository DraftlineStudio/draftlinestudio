package plotwalk

import (
	"strings"

	"draftline/internal/entityresolution"
	"draftline/internal/types"
)

// The name-form producer: how a character's name actually works. A name
// carrying an honorific anywhere ("Sgt Keller", "Dr Chen") is a surname; a
// multi-token head is a full name; a bare single token with no honorific
// usage is presumed a given name. "No established given name" and "no
// established surname" are different findings, and this is where the
// distinction is proven.

func nameFacts(ctx *chapterContext) []types.Fact {
	var facts []types.Fact
	for _, entry := range ctx.roster {
		// A bare name proves a title only through the unambiguous set, so a
		// given name like Lance or Earl is never mistaken for a rank.
		head, titles := entityresolution.StripHonorifics(entry.Name, entityresolution.UnambiguousHonorifics)
		tokens := entityresolution.TokenizeName(head)
		sentIdx, start, end, observed := firstMention(ctx, entry.Key)
		if sentIdx < 0 {
			continue
		}
		sawHonorific := len(titles) > 0
		for _, alias := range entry.Aliases {
			if _, aliasTitles := entityresolution.StripHonorifics(alias, entityresolution.UnambiguousHonorifics); len(aliasTitles) > 0 {
				sawHonorific = true
			}
		}
		if !sawHonorific {
			sawHonorific = honorificBeforeAnyMention(ctx, entry.Key)
		}

		form, confidence := "", 0.0
		switch {
		case len(tokens) >= 2:
			form, confidence = "full", .95
		case sawHonorific:
			form, confidence = "surname", .9
		default:
			form, confidence = "given-presumed", .6
		}
		facts = append(facts, ctx.fact("name.form", sentIdx, start, end, []string{entry.Key}, observed, form, "honorifics", confidence))
	}
	return facts
}

func firstMention(ctx *chapterContext, key string) (sentIdx, start, end int, observed string) {
	for i, mentions := range ctx.mentions {
		for _, mention := range mentions {
			if mention.Key == key {
				sent := ctx.sents[i]
				return i, sent.Start + mention.Start, sent.Start + mention.End, sent.Text[mention.Start:mention.End]
			}
		}
	}
	return -1, 0, 0, ""
}

// honorificBeforeAnyMention reports whether any occurrence of the character's
// name is immediately preceded by an honorific token ("Sgt Keller" proves
// Keller is a surname even when the roster entry is bare "Keller").
func honorificBeforeAnyMention(ctx *chapterContext, key string) bool {
	for i, mentions := range ctx.mentions {
		text := ctx.sents[i].Text
		for _, mention := range mentions {
			if mention.Key != key {
				continue
			}
			before := strings.TrimRight(text[:mention.Start], " ")
			words := tokenizeWords(before)
			if len(words) == 0 {
				continue
			}
			last := words[len(words)-1].word
			if entityresolution.UnambiguousHonorifics[strings.ToLower(strings.TrimSuffix(last, "."))] ||
				entityresolution.IsHonorificAbbrev(last) {
				return true
			}
		}
	}
	return false
}
