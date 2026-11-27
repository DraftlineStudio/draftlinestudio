package plotwalk

import (
	"regexp"
	"strconv"
	"strings"

	"draftline/internal/types"
)

// The POV producer: whether the narration speaks in first person, who the
// narrator might be, and — once the writer has named them — their presence.
// First-person pronouns inside quotes belong to the speaker, never the
// narrator, so every count and pattern here excludes quoted spans.

var (
	// fpPronounRe: first-person pronouns; "I" must be capitalized, the rest
	// match anywhere.
	fpPronounRe = regexp.MustCompile(`\bI\b|(?i:\b(?:me|my|mine|myself)\b)`)

	// selfIntroRe: the narrator stating their own name in narration
	// ("Call me Wren", "My name is Liv Harrow").
	selfIntroRe = regexp.MustCompile(`\b(?i:my\s+name\s+is|my\s+name['’]s|call\s+me|everyone\s+calls\s+me|they\s+call\s+me)\s+(\p{Lu}[\pL'’-]*(?:\s+\p{Lu}[\pL'’-]*){0,2})`)

	// appositiveIRe: the narrator naming themself in apposition
	// ("I, Liv Harrow, swore the oath").
	appositiveIRe = regexp.MustCompile(`\bI,\s+(\p{Lu}[\pL'’-]*(?:\s+\p{Lu}[\pL'’-]*){0,2}),`)

	// vocativeBeforeRe / vocativeAfterRe frame a name set off inside a quote
	// as an address: ", Liv," or ", Liv?" before the closing quote.
	vocativeBeforeRe = regexp.MustCompile(`,\s*$`)
	vocativeAfterRe  = regexp.MustCompile(`^\s*[,.!?…;:—–"”'’]`)
)

func povFacts(ctx *chapterContext) []types.Fact {
	count := 0
	fpSentences := 0
	firstIdx, firstStart, firstEnd := -1, 0, 0
	sceneFP := map[int][3]int{} // scene → first first-person span (sentIdx, start, end)
	for i, sent := range ctx.sents {
		inSentence := false
		for _, match := range fpPronounRe.FindAllStringIndex(sent.Text, -1) {
			if ctx.quoted(i, match[0], match[1]) {
				continue
			}
			count++
			inSentence = true
			if firstIdx < 0 {
				firstIdx, firstStart, firstEnd = i, match[0], match[1]
			}
			if _, seen := sceneFP[ctx.scene[i]]; !seen {
				sceneFP[ctx.scene[i]] = [3]int{i, match[0], match[1]}
			}
		}
		if inSentence {
			fpSentences++
		}
	}
	var facts []types.Fact
	// Density, not presence: an italicized thought or a quoted letter puts a
	// few first-person pronouns in any third-person chapter, so the claim
	// needs first person in a real share of the narration.
	if fpSentences >= 5 && fpSentences*10 >= len(ctx.sents) {
		sent := ctx.sents[firstIdx]
		facts = append(facts, ctx.fact("pov.first-person", firstIdx, sent.Start+firstStart, sent.Start+firstEnd,
			nil, strconv.Itoa(count), "narration", "measure:pov", .9))
		facts = append(facts, narratorEvidenceFacts(ctx)...)
	}
	// Presence: a named narrator is in every scene their "I" narrates.
	if ctx.input.Narrator != "" {
		for scene, span := range sceneFP {
			_ = scene
			sent := ctx.sents[span[0]]
			facts = append(facts, ctx.fact("presence.mention", span[0], sent.Start+span[1], sent.Start+span[2],
				[]string{ctx.input.Narrator}, "", "first-person", "pov:narrator", .9))
		}
	}
	return facts
}

// narratorEvidenceFacts collects the deterministic hints at who "I" is:
// self-introductions in narration, and quotes addressed at the narrator
// ("..., Liv," spoken by someone else while the narration says "me").
func narratorEvidenceFacts(ctx *chapterContext) []types.Fact {
	var facts []types.Fact
	for i, sent := range ctx.sents {
		if sent.Kind == "narration" {
			for _, re := range []*regexp.Regexp{selfIntroRe, appositiveIRe} {
				for _, match := range re.FindAllStringSubmatchIndex(sent.Text, -1) {
					name := sent.Text[match[2]:match[3]]
					first := strings.ToLower(strings.Fields(name)[0])
					if properPlaceStop[first] || isHonorificWord(first) {
						continue
					}
					facts = append(facts, ctx.fact("narrator.evidence", i, sent.Start+match[2], sent.Start+match[3],
						nil, name, "self-introduction", "pattern:self-intro", .8))
				}
			}
			continue
		}
		// Vocative: a roster name set off by commas inside the quote, spoken
		// by someone else, in a sentence whose narration is first-person.
		if !fpPronounRe.MatchString(sent.Unquoted) {
			continue
		}
		for _, mention := range ctx.mentions[i] {
			if !ctx.quoted(i, mention.Start, mention.End) {
				continue
			}
			if !vocativeBeforeRe.MatchString(sent.Text[:mention.Start]) || !vocativeAfterRe.MatchString(sent.Text[mention.End:]) {
				continue
			}
			if speaker, ok := ctx.speakerOf[i]; ok && speaker == mention.Key {
				continue // the speaker naming themself is not an address
			}
			name := ctx.nameOf[mention.Key]
			if name == "" {
				name = sent.Text[mention.Start:mention.End]
			}
			facts = append(facts, ctx.fact("narrator.evidence", i, sent.Start+mention.Start, sent.Start+mention.End,
				nil, name, "vocative", "pattern:vocative", .6))
		}
	}
	return facts
}

// FirstPersonPronouns returns the first-person pronoun spans in text, for
// callers crediting narration to an assigned narrator.
func FirstPersonPronouns(text string) [][]int {
	return fpPronounRe.FindAllStringIndex(text, -1)
}

// SuggestNarrator returns the one narrator the evidence agrees on across a
// book's facts: a first-person measurement plus either a self-introduction
// or two independent vocatives, all naming the same character. Conflicting
// names suggest nothing — the writer decides.
func SuggestNarrator(facts []types.Fact) (string, bool) {
	firstPerson := false
	votes := map[string]int{}
	selfIntro := map[string]bool{}
	display := map[string]string{}
	for _, fact := range facts {
		switch fact.Type {
		case "pov.first-person":
			firstPerson = true
		case "narrator.evidence":
			key := strings.ToLower(fact.Object)
			votes[key]++
			display[key] = fact.Object
			if fact.Qualifier == "self-introduction" {
				selfIntro[key] = true
			}
		}
	}
	if !firstPerson || len(votes) != 1 {
		return "", false
	}
	for key, count := range votes {
		if selfIntro[key] || count >= 2 {
			return display[key], true
		}
	}
	return "", false
}
