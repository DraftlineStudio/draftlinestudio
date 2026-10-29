package plotwalk

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"draftline/internal/types"
)

// The location producer: where a scene is. A place is proven by a
// preposition plus a curated place noun ("in the interrogation room"), or by
// a roster possessive in front of one ("Quill's workshop"). Each distinct
// place surfaces once per scene; narration carries no subject, attributed
// dialogue carries the speaker (a character naming a place is a claim of
// theirs, not the narrator's).

func locationFacts(ctx *chapterContext) []types.Fact {
	facts, seen := primaryLocationFacts(ctx)
	// Entity pass: the focus thread binds copular pronouns, descriptors, and
	// former names to the places the primary pass proved.
	facts = append(facts, entityFacts(ctx, facts)...)
	// Canon pass: a proper place proven anywhere in the chapter, or supplied
	// by the caller as book-level canon, resolves its other occurrences
	// deterministically. "RocBar came next" proves nothing alone, but once
	// "into RocBar" has proven RocBar a place, the mention is a reference to
	// that place.
	facts = append(facts, canonFacts(ctx, canonPlaces(ctx, facts), facts, seen)...)
	return facts
}

func primaryLocationFacts(ctx *chapterContext) ([]types.Fact, map[string]bool) {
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
		lexiconMatches := locationRe.FindAllStringSubmatchIndex(sent.Text, -1)
		lexiconMatches = append(lexiconMatches, motionToPlaceRe.FindAllStringSubmatchIndex(sent.Text, -1)...)
		for _, match := range lexiconMatches {
			end, placeEnd := match[1], match[3]
			if tail := compoundTailRe.FindStringIndex(sent.Text[end:]); tail != nil {
				end += tail[1]
				placeEnd = end
			}
			emit(match[0], end, sent.Text[match[2]:placeEnd], .75)
			claimed = append(claimed, [2]int{match[0], end})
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
		// The proper-noun patterns defer to the fuller lexicon matches above
		// ("Quill's workshop" beats "Quill's").
		properMatches := properPlaceRe.FindAllStringSubmatchIndex(sent.Text, -1)
		properMatches = append(properMatches, motionToRe.FindAllStringSubmatchIndex(sent.Text, -1)...)
		properMatches = append(properMatches, ofPlaceRe.FindAllStringSubmatchIndex(sent.Text, -1)...)
		for _, match := range properMatches {
			if overlapsAny(claimed, match[2], match[3]) {
				continue
			}
			if place, confidence, producer, ok := properLocation(ctx, i, sent.Text, match); ok {
				end := match[3]
				if possessiveSpan(sent.Text[match[2]:match[3]]) {
					rest := sent.Text[match[3]:]
					if tail := possessiveTailPlaceRe.FindStringIndex(rest); tail != nil {
						// "O'Callaghan's back room": the governed place phrase joins
						// the fact, and the bare name is claimed for this scene.
						end = match[3] + tail[1]
						place = strings.Join(strings.Fields(sent.Text[match[2]:end]), " ")
						seen[strconv.Itoa(scene)+"\x00"+strings.ToLower(sent.Text[match[2]:match[3]])] = true
					} else if possessiveGovernsObject(rest) {
						continue // "Mara's coat": the possessive governs an object, not an elided place
					}
				}
				emitProper(ctx, &facts, seen, scene, i, match[2], end, place, confidence, producer)
				claimed = append(claimed, [2]int{match[2], end})
				// Coordination: "between JoKo's and The Brass Ox" proves both.
				for {
					coord := coordPlaceRe.FindStringSubmatchIndex(sent.Text[end:])
					if coord == nil {
						break
					}
					cstart, cend := end+coord[2], end+coord[3]
					pseudo := []int{cstart, cend, cstart, cend}
					cplace, cconf, cprod, cok := properLocation(ctx, i, sent.Text, pseudo)
					if !cok {
						break
					}
					emitProper(ctx, &facts, seen, scene, i, cstart, cend, cplace, cconf, cprod)
					claimed = append(claimed, [2]int{cstart, cend})
					end = cend
				}
			}
		}
		// Predication: a sentence opening with a proper noun that sits,
		// stands or looms somewhere introduces a place. Tighter than the
		// preposition rule: the phrase must be possessive or NER-endorsed,
		// or a lone capitalized subject doing the sitting is a person.
		if match := placePredicationRe.FindStringSubmatchIndex(sent.Text); match != nil &&
			sent.Kind == "narration" && predicationClause(sentenceClause(sent.Text[match[1]:])) &&
			!overlapsAny(claimed, match[2], match[3]) {
			if place, confidence, producer, ok := properLocation(ctx, i, sent.Text, match); ok {
				possessive := possessiveSpan(sent.Text[match[2]:match[3]])
				if possessive || producer == "ner:place" || structuralPlaceShield(sent.Text[match[2]:match[3]]) {
					emitProper(ctx, &facts, seen, scene, i, match[2], match[3], place, confidence, producer)
				}
			}
		}
	}
	return facts, seen
}

// canonPlaces collects the names the canon pass may resolve: objects of
// proper location facts (plus the bare possessive a governed phrase hangs
// off) and caller-supplied known places, minus any roster character's name.
func canonPlaces(ctx *chapterContext, facts []types.Fact) []string {
	surfaces := map[string]bool{}
	for i := range ctx.sents {
		for _, mention := range ctx.mentions[i] {
			surfaces[strings.ToLower(ctx.sents[i].Text[mention.Start:mention.End])] = true
		}
	}
	seen := map[string]bool{}
	var names []string
	add := func(name string) {
		name = strings.Join(strings.Fields(name), " ")
		key := strings.ToLower(name)
		base := strings.TrimSuffix(strings.TrimSuffix(key, "'s"), "’s")
		if name == "" || seen[key] || surfaces[key] || surfaces[base] {
			return
		}
		seen[key] = true
		names = append(names, name)
	}
	for _, fact := range facts {
		if fact.Type == "entity.kind" {
			// A copular-proven place class canonizes its entity.
			for _, name := range fact.SubjectNames {
				add(name)
			}
			continue
		}
		if fact.Type != "setting.location" || fact.Qualifier != "proper" {
			continue
		}
		add(fact.Object)
		for _, mark := range []string{"'s ", "’s "} {
			if idx := strings.Index(fact.Object, mark); idx > 0 {
				add(fact.Object[:idx+len(mark)-1])
			}
		}
	}
	for _, name := range ctx.input.KnownPlaces {
		add(name)
	}
	return names
}

// canonFacts emits one reference per scene for each canon place occurrence
// the first pass left unclaimed.
func canonFacts(ctx *chapterContext, canon []string, existing []types.Fact, seen map[string]bool) []types.Fact {
	claimedAt := map[int][][2]int{}
	for _, fact := range existing {
		if fact.Type == "setting.location" {
			claimedAt[fact.SentenceIndex] = append(claimedAt[fact.SentenceIndex], [2]int{fact.StartOffset, fact.EndOffset})
		}
	}
	var facts []types.Fact
	for i, sent := range ctx.sents {
		for _, name := range canon {
			for _, variant := range canonVariants(name) {
				for _, start := range literalHits(sent.Text, variant) {
					key := strconv.Itoa(ctx.scene[i]) + "\x00" + strings.ToLower(name)
					if seen[key] {
						continue
					}
					end := start + len(variant)
					if overlapsAny(claimedAt[i], sent.Start+start, sent.Start+end) {
						continue // the span already carries a location fact
					}
					var subjects []string
					if ctx.quoted(i, start, end) {
						speaker, ok := ctx.speakerOf[i]
						if !ok {
							continue
						}
						subjects = []string{speaker}
					}
					seen[key] = true
					facts = append(facts, ctx.fact("setting.location", i, sent.Start+start, sent.Start+end,
						subjects, name, "reference", "canon:place", .6))
				}
			}
		}
	}
	return facts
}

// canonVariants lists the short forms a canon name may appear under: itself
// first, then its last token with a possessive ("El Hefe" → "Hefe's").
func canonVariants(name string) []string {
	variants := []string{name}
	tokens := strings.Fields(name)
	last := strings.TrimSuffix(strings.TrimSuffix(tokens[len(tokens)-1], "’s"), "'s")
	if len(tokens) > 1 && len(last) > 2 {
		variants = append(variants, last+"'s", last+"’s")
	}
	return variants
}

// literalHits finds word-bounded occurrences of name in text.
func literalHits(text, name string) []int {
	var hits []int
	for from := 0; ; {
		idx := strings.Index(text[from:], name)
		if idx < 0 {
			break
		}
		start := from + idx
		end := start + len(name)
		from = end
		if start > 0 {
			if r, _ := utf8.DecodeLastRuneInString(text[:start]); unicode.IsLetter(r) || unicode.IsDigit(r) {
				continue
			}
		}
		if end < len(text) {
			if r, _ := utf8.DecodeRuneInString(text[end:]); unicode.IsLetter(r) || unicode.IsDigit(r) {
				continue
			}
		}
		hits = append(hits, start)
	}
	return hits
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
	if person && !possessive && !structuralPlaceShield(text[match[2]:match[3]]) {
		return "", 0, "", false // NER person, and nothing in the name's shape refutes it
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
