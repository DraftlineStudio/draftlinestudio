package plotwalk

import (
	"strconv"
	"strings"

	"draftline/internal/types"
)

// The location producer: where a scene is. A place is proven by a
// preposition plus a curated place noun ("in the interrogation room"), or by
// a roster possessive in front of one ("Quill's workshop"). Each distinct
// place surfaces once per scene; narration carries no subject, attributed
// dialogue carries the speaker (a character naming a place is a claim of
// theirs, not the narrator's).

func locationFacts(ctx *chapterContext) []types.Fact {
	var facts []types.Fact
	seen := map[string]bool{} // scene\x00place → already surfaced
	scene := 0
	for i, sent := range ctx.sents {
		if ctx.scene[i] != scene {
			scene = ctx.scene[i]
		}
		emit := func(start, end int, place string, confidence float64) {
			place = strings.Join(strings.Fields(place), " ")
			key := strconv.Itoa(scene) + "\x00" + strings.ToLower(place)
			if seen[key] {
				return
			}
			var subjects []string
			if ctx.quoted(i, start, end) {
				speaker, ok := ctx.speakerOf[i]
				if !ok {
					return // an unattributed voice cannot carry a place claim
				}
				subjects = []string{speaker}
			}
			seen[key] = true
			facts = append(facts, ctx.fact("setting.location", i, sent.Start+start, sent.Start+end,
				subjects, place, "", "lexicon:place", confidence))
		}

		var claimed [][2]int
		for _, match := range locationRe.FindAllStringSubmatchIndex(sent.Text, -1) {
			emit(match[0], match[1], sent.Text[match[2]:match[3]], .75)
			claimed = append(claimed, [2]int{match[0], match[1]})
		}
		for _, mention := range ctx.mentions[i] {
			rest := sent.Text[mention.End:]
			if match := possessivePlaceRe.FindStringSubmatchIndex(rest); match != nil {
				owner := sent.Text[mention.Start:mention.End]
				place := owner + "'s " + rest[match[2]:match[3]]
				emit(mention.Start, mention.End+match[1], place, .8)
				claimed = append(claimed, [2]int{mention.Start, mention.End + match[1]})
			}
		}
		// The proper-noun pattern defers to the fuller lexicon matches above
		// ("Quill's workshop" beats "Quill's").
		for _, match := range properPlaceRe.FindAllStringSubmatchIndex(sent.Text, -1) {
			if overlapsAny(claimed, match[2], match[3]) {
				continue
			}
			if place, confidence, producer, ok := properLocation(ctx, i, sent.Text, match); ok {
				end := match[3]
				if possessiveSpan(sent.Text[match[2]:match[3]]) {
					rest := sent.Text[match[3]:]
					if tail := possessiveTailPlaceRe.FindStringIndex(rest); tail != nil {
						// "O'Callaghan's back room": the governed place phrase joins the fact.
						end = match[3] + tail[1]
						place = strings.Join(strings.Fields(sent.Text[match[2]:end]), " ")
					} else if possessiveGovernsObject(rest) {
						continue // "Mara's coat": the possessive governs an object, not an elided place
					}
				}
				emitProper(ctx, &facts, seen, scene, i, match[2], end, place, confidence, producer)
			}
		}
		// Predication: a sentence opening with a proper noun that sits,
		// stands or looms somewhere introduces a place. Tighter than the
		// preposition rule: the phrase must be possessive or NER-endorsed,
		// or a lone capitalized subject doing the sitting is a person.
		if match := placePredicationRe.FindStringSubmatchIndex(sent.Text); match != nil &&
			sent.Kind == "narration" && placeClauseRe.MatchString(sentenceClause(sent.Text[match[1]:])) &&
			!overlapsAny(claimed, match[2], match[3]) {
			if place, confidence, producer, ok := properLocation(ctx, i, sent.Text, match); ok {
				possessive := possessiveSpan(sent.Text[match[2]:match[3]])
				if possessive || producer == "ner:place" {
					emitProper(ctx, &facts, seen, scene, i, match[2], match[3], place, confidence, producer)
				}
			}
		}
	}
	return facts
}

// properLocation filters a capitalized run after a preposition down to a
// place the engine can defend: not a roster character (unless possessive),
// not a calendar word or language, not an honorific lead-in, and not a span
// prose/v3's NER reads as a person without a possessive.
func properLocation(ctx *chapterContext, sentIdx int, text string, match []int) (place string, confidence float64, producer string, ok bool) {
	phrase := strings.TrimRight(text[match[2]:match[3]], "'’")
	tokens := tokenizeWords(phrase)
	if len(tokens) == 0 {
		return "", 0, "", false
	}
	first := tokens[0].lower
	if properPlaceStop[first] || properPlaceStop[strings.ToLower(phrase)] || isHonorificWord(first) {
		return "", 0, "", false
	}
	possessive := possessiveSpan(text[match[2]:match[3]])
	if rosterPhrase(ctx, sentIdx, text, match[2], match[3]) && !possessive {
		return "", 0, "", false // a bare character name after "at" is a person, not a place
	}
	person, nonPerson := ctx.nerClassification(ctx.sents[sentIdx].Start+match[2], ctx.sents[sentIdx].Start+match[3])
	if person && !possessive {
		return "", 0, "", false
	}
	place = strings.Join(strings.Fields(text[match[2]:match[3]]), " ")
	if nonPerson {
		return place, .75, "ner:place", true
	}
	return place, .6, "pattern:proper-place", true
}

func emitProper(ctx *chapterContext, facts *[]types.Fact, seen map[string]bool, scene, sentIdx, start, end int, place string, confidence float64, producer string) {
	key := strconv.Itoa(scene) + "\x00" + strings.ToLower(place)
	if seen[key] {
		return
	}
	var subjects []string
	if ctx.quoted(sentIdx, start, end) {
		speaker, ok := ctx.speakerOf[sentIdx]
		if !ok {
			return
		}
		subjects = []string{speaker}
	}
	seen[key] = true
	sent := ctx.sents[sentIdx]
	*facts = append(*facts, ctx.fact("setting.location", sentIdx, sent.Start+start, sent.Start+end,
		subjects, place, "proper", producer, confidence))
}

// sentenceClause cuts the text at the first sentence-internal boundary.
func sentenceClause(text string) string {
	if cut := strings.IndexAny(text, ".!?;\n"); cut >= 0 {
		return text[:cut]
	}
	return text
}

func overlapsAny(spans [][2]int, start, end int) bool {
	for _, span := range spans {
		if start < span[1] && end > span[0] {
			return true
		}
	}
	return false
}

// rosterPhrase reports whether the span is exactly a roster mention, with at
// most a trailing possessive: "Mara's" is, "Mara's Emporium" is a place
// named after her.
func rosterPhrase(ctx *chapterContext, sentIdx int, text string, start, end int) bool {
	for _, mention := range ctx.mentions[sentIdx] {
		if mention.Start != start || mention.End > end {
			continue
		}
		tail := text[mention.End:end]
		if tail == "" || tail == "'s" || tail == "’s" {
			return true
		}
	}
	return false
}
