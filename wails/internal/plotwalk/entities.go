package plotwalk

import (
	"regexp"
	"strings"
	"unicode"

	"draftline/internal/types"
)

// The entity producer: the focus thread and what it licenses. A paragraph
// introduces a place, and the sentences after it describe it through
// pronouns; "It" never refers to a person, so while exactly one non-person
// proper noun holds the paragraph's focus, a copular "It was a nightclub"
// binds to it deterministically. The binding yields the entity's kind (which
// canonizes it for the reference pass), its atomic descriptors, and former
// names.

var (
	// copularRe: a neuter pronoun being something — the anaphoric claim the
	// focus thread resolves.
	copularRe = regexp.MustCompile(`^\s*(?:It|This|That)\s+(?i:was|is|had\s+been|became|remained|would\s+become)\s+(?:(?i:a|an|the)\s+)?`)

	// oneOfRe: the "one of those" hedge in front of a copular class.
	oneOfRe = regexp.MustCompile(`^(?i:one\s+of\s+(?:those|these|the)\s+)`)

	// selfNameRe: a quoted name a business gives itself.
	selfNameRe = regexp.MustCompile(`[“"]\s*(\p{Lu}[^”"]{1,40}?)[,.!]?\s*[”"],?\s+(?i:they|it)\s+call(?:ed|s)?\s+(?i:themselves|itself)`)

	// ownedFeatureRe: a possessive subject whose feature does something
	// structural ("Hefe's wooden planter boxes lined the sidewalk").
	ownedFeatureRe = regexp.MustCompile(`^\s*(\p{Lu}[\pL'’-]*['’]s)\s+((?:[\pL-]+\s+){0,4}?[\pL-]+)\s+(?i:lined|flanked|framed|hung|stood|sat|ran|rose|glowed|faced|guarded|covered|filled|marked|crowded|stretched|leaned|spilled|lit)\b`)

	// featureTailRe: a building-feature noun phrase behind a spatial
	// preposition ("behind a faded clapboard storefront").
	featureTailRe = regexp.MustCompile(`(?i)\b(?:in\s+front\s+of|behind|beneath|above|below|under)\s+(?:a|an|the)\s+([^.;]{3,70}?(?:facade|storefront|awning|entrance|doorway|marquee|signage|sign))\b`)

	// classCutRe ends the class segment of a copular complement before any
	// modifier clause ("an Irish pub | with a late-night kitchen") or
	// reduced relative ("bar concepts | focused on loud music").
	classCutRe = regexp.MustCompile(`[,;]|\s(?i:with|at|in|on|near|for|of|from|by|over|behind|beside|above|below|along|across|beyond|toward|towards|that|which|where|and|but|or|though|focused|known|famous|devoted|dedicated|built|centered|aimed)\s`)

	// placeNounExactRe: one word that is a place noun; placeNounWordRe finds
	// them inside a segment.
	placeNounExactRe = regexp.MustCompile(`(?i)^` + placeNouns + `$`)
	placeNounWordRe  = regexp.MustCompile(`(?i)\b` + placeNouns + `\b`)

	// formerNameRe: an explicit earlier name for the focus entity.
	formerNameRe = regexp.MustCompile(`\b(?i:used\s+to\s+be\s+called|formerly\s+called|once\s+called|formerly\s+known\s+as|previously\s+known\s+as|rebranded\s+from|renamed\s+from)\s+(?:(?i:the)\s+)?(\p{Lu}[\pL\d'’-]*(?:\s+[\p{Lu}\d][\pL\d'’-]*){0,3})`)

	segmentSplitRe   = regexp.MustCompile(`[,;]|\s(?i:and|with)\s`)
	segmentSplitInRe = regexp.MustCompile(`[,;]|\s(?i:and|with|in)\s`)
)

// classHeadAllow are head nouns a place class may hide behind ("a nightclub
// concept"); any other head means the place noun is a modifier ("a car
// ride") and proves nothing.
var classHeadAllow = map[string]bool{
	"concept": true, "place": true, "spot": true, "joint": true, "venue": true,
	"establishment": true, "operation": true, "fixture": true, "institution": true,
}

// segmentLeadDrop are words stripped from a descriptor's front.
var segmentLeadDrop = map[string]bool{"a": true, "an": true, "the": true, "just": true, "still": true, "all": true, "even": true}

// segmentBadLead starts a clause or a positional phrase, not a descriptor.
var segmentBadLead = map[string]bool{
	"it": true, "he": true, "she": true, "they": true, "there": true,
	"that": true, "this": true, "was": true, "is": true, "were": true,
	"had": true, "has": true, "have": true, "and": true, "but": true,
	"or": true, "of": true, "off": true, "at": true, "on": true, "in": true,
	"into": true, "with": true, "to": true, "for": true, "from": true,
	"by": true, "near": true, "behind": true, "beside": true, "above": true,
	"below": true, "over": true, "under": true, "toward": true,
	"towards": true, "across": true, "along": true, "beyond": true,
	"out": true, "up": true, "down": true,
}

func entityFacts(ctx *chapterContext, locFacts []types.Fact) []types.Fact {
	properAt := map[int][]types.Fact{}
	for _, fact := range locFacts {
		if fact.Type == "setting.location" && fact.Qualifier == "proper" {
			properAt[fact.SentenceIndex] = append(properAt[fact.SentenceIndex], fact)
		}
	}
	var facts []types.Fact
	focus, focusScene, focusBlock := "", -1, -1
	for i, sent := range ctx.sents {
		if ctx.scene[i] != focusScene || sent.Block != focusBlock {
			focus = ""
		}
		focusScene, focusBlock = ctx.scene[i], sent.Block
		if sent.Kind != "narration" {
			if focus != "" {
				facts = append(facts, selfNameFacts(ctx, i, focus)...)
			}
			continue
		}
		if focus != "" && !ctx.hasFiniteVerb(i) {
			// A verbless fragment inside the focus run describes the focus
			// ("Velvet rope out front, doormen in tuxedos").
			facts = append(facts, fragmentDetails(ctx, i, focus)...)
			continue // a fragment cannot rebind focus
		}
		if focus != "" {
			facts = append(facts, copularFacts(ctx, i, focus)...)
			facts = append(facts, aliasFacts(ctx, i, focus)...)
			facts = append(facts, ownedFeatureFacts(ctx, i, focus)...)
		}
		facts = append(facts, predicationDetails(ctx, i, properAt[i])...)
		if name := properSubject(ctx, i); name != "" {
			// A short variant keeps the established name ("Hefe's" stays
			// "El Hefe"); a new entity takes over.
			if focus == "" || !sameEntity(name, focus) {
				focus = name
			}
		} else if n := len(properAt[i]); n > 0 {
			focus = properAt[i][n-1].Object
		}
	}
	return facts
}

// sameEntity reports whether a short name is a variant of a canonical one:
// the same name, or its last token, with possessives ignored.
func sameEntity(variant, canonical string) bool {
	strip := func(name string) string {
		return strings.ToLower(strings.TrimSuffix(strings.TrimSuffix(name, "’s"), "'s"))
	}
	base, canon := strip(variant), strip(canonical)
	if base == canon {
		return true
	}
	tokens := strings.Fields(canon)
	return len(tokens) > 1 && tokens[len(tokens)-1] == base
}

// properSubject returns the focus candidate a sentence opens with: a POS
// proper-noun run that is not a roster character, does not merely possess a
// common noun ("Harlan's knife came next" is about the knife), and that NER
// does not read as an unshielded person.
func properSubject(ctx *chapterContext, sentIdx int) string {
	toks := ctx.sentenceTokens(sentIdx)
	if len(toks) == 0 {
		return ""
	}
	sent := ctx.sents[sentIdx]
	first := 0
	if toks[0].tag == "DT" && startsUpper(toks[0].text) && len(toks) > 1 {
		first = 1 // "The Gilded Fern": the article joins the name below
	}
	end := first
	for end < len(toks) && end-first < 5 {
		tag := toks[end].tag
		// Brand camel case joins the run whatever the tagger said: the
		// perceptron mis-tags unknown coinages by context ("RocBar came
		// next" tags RocBar as a verb mid-chapter), and the word's shape is
		// stronger evidence than its guess.
		if tag == "NNP" || tag == "NNPS" || (tag == "POS" && end > first) ||
			(startsUpper(toks[end].text) && brandCapital(toks[end].text)) {
			end++
			continue
		}
		break
	}
	if end == first {
		return ""
	}
	if toks[end-1].tag == "POS" {
		return "" // the possessive governs what follows, it is not the subject
	}
	relStart, relEnd := toks[0].start-sent.Start, toks[end-1].end-sent.Start
	if first == 1 && relStart < 0 {
		return ""
	}
	phrase := sent.Text[relStart:relEnd]
	if isHonorificWord(strings.ToLower(strings.TrimSuffix(strings.Fields(phrase)[0], "."))) {
		return ""
	}
	for _, mention := range ctx.mentions[sentIdx] {
		if mention.Start >= relStart && mention.Start < relEnd {
			return "" // a roster character is never an "It" antecedent
		}
	}
	shielded := first == 1 || structuralPlaceShield(phrase)
	person, nonPerson := ctx.nerClassification(sent.Start+relStart, sent.Start+relEnd)
	if person && !shielded {
		return ""
	}
	if end-first == 1 && !shielded && !nonPerson {
		// The tagger over-tags sentence-initial capitals as NNP ("Front
		// lights washed..."), so a lone one needs corroboration.
		return ""
	}
	return phrase
}

func startsUpper(word string) bool {
	for _, r := range word {
		return unicode.IsUpper(r)
	}
	return false
}

// structuralPlaceShield reports whether a name's shape refutes a person
// reading: a leading article ("The Gilded Fern"), a possessive ("Vinnie's",
// "JoJo's Shake Bar"), or brand-style camel case ("RocBar"). NER judges
// names by shape and misreads business names as people; these shapes are the
// counter-evidence.
func structuralPlaceShield(phrase string) bool {
	tokens := strings.Fields(phrase)
	if len(tokens) == 0 {
		return false
	}
	if len(tokens) >= 2 && leadingArticles[tokens[0]] {
		return true
	}
	if strings.Contains(phrase, "'s") || strings.Contains(phrase, "’s") {
		return true
	}
	for _, token := range tokens {
		if brandCapital(token) {
			return true
		}
	}
	return false
}

// leadingArticles start business names, not person names; foreign articles
// included ("El Hefe", "La Perla").
var leadingArticles = map[string]bool{
	"The": true, "A": true, "An": true,
	"El": true, "La": true, "Los": true, "Las": true,
	"Le": true, "Les": true, "Il": true, "Der": true, "Die": true, "Das": true,
}

// brandCapital reports camel case that surnames do not use: an uppercase
// rune directly after a lowercase one, ignoring patronymic prefixes
// (McAllister and DiMaggio are people; RocBar is not a person).
func brandCapital(word string) bool {
	for _, prefix := range []string{"Mc", "Mac", "Fitz", "Di", "De", "Da", "La", "Le", "Lo", "Van", "Von", "St"} {
		if strings.HasPrefix(word, prefix) {
			word = word[len(prefix):]
			break
		}
	}
	prevLower := false
	for _, r := range word {
		if prevLower && unicode.IsUpper(r) {
			return true
		}
		prevLower = unicode.IsLower(r)
	}
	return false
}

// copularFacts resolves "It was a <class> ..." against the focus: the class
// (when its head is a place noun) and the descriptor segments.
func copularFacts(ctx *chapterContext, sentIdx int, focus string) []types.Fact {
	sent := ctx.sents[sentIdx]
	match := copularRe.FindStringIndex(sent.Text)
	if match == nil {
		return nil
	}
	base := match[1]
	complement := sent.Text[base:]
	if hedge := oneOfRe.FindStringIndex(complement); hedge != nil {
		base += hedge[1]
		complement = complement[hedge[1]:]
	}
	classSeg := complement
	if cut := classCutRe.FindStringIndex(complement); cut != nil {
		classSeg = complement[:cut[0]]
	}
	classSeg = strings.TrimRight(classSeg, " .,;:!?'\"’”")
	if len(placeNounWordRe.FindAllString(classSeg, -1)) != 1 {
		return nil // two place nouns ("a long car ride home") leave the head ambiguous
	}
	words := strings.Fields(classSeg)
	class := ""
	if n := len(words); n > 0 {
		last := singular(strings.ToLower(words[n-1]))
		if placeNounExactRe.MatchString(last) {
			class = last
		} else if classHeadAllow[last] && n >= 2 && placeNounExactRe.MatchString(singular(strings.ToLower(words[n-2]))) {
			class = singular(strings.ToLower(words[n-2]))
		}
	}
	if class == "" {
		return nil // an abstract complement ("It was a mistake") binds nothing
	}
	facts := []types.Fact{ctx.fact("entity.kind", sentIdx, sent.Start+base, sent.Start+base+len(classSeg),
		[]string{focus}, class, "copular", "anaphora:copular", .7)}
	for _, seg := range splitSegments(complement, base, false) {
		facts = append(facts, ctx.fact("entity.detail", sentIdx, sent.Start+seg.start, sent.Start+seg.end,
			[]string{focus}, seg.text, "", "anaphora:copular", .6))
	}
	return facts
}

// singular strips a plain plural so "concepts" matches "concept".
func singular(word string) string {
	if strings.HasSuffix(word, "s") && !strings.HasSuffix(word, "ss") {
		return strings.TrimSuffix(word, "s")
	}
	return word
}

// selfNameFacts resolves a quoted self-given name against the focus
// ("“Oxhouse Cantina,” they called themselves").
func selfNameFacts(ctx *chapterContext, sentIdx int, focus string) []types.Fact {
	sent := ctx.sents[sentIdx]
	if len(ctx.mentions[sentIdx]) > 0 {
		return nil
	}
	match := selfNameRe.FindStringSubmatchIndex(sent.Text)
	if match == nil {
		return nil
	}
	name := sent.Text[match[2]:match[3]]
	return []types.Fact{ctx.fact("entity.alias", sentIdx, sent.Start+match[2], sent.Start+match[3],
		[]string{focus}, name, "self-styled", "anaphora:pronoun", .65)}
}

// ownedFeatureFacts turns a possessive subject's structural feature and any
// spatial feature phrase into descriptors of the focus entity.
func ownedFeatureFacts(ctx *chapterContext, sentIdx int, focus string) []types.Fact {
	sent := ctx.sents[sentIdx]
	match := ownedFeatureRe.FindStringSubmatchIndex(sent.Text)
	if match == nil || !sameEntity(sent.Text[match[2]:match[3]], focus) {
		return nil
	}
	var facts []types.Fact
	if seg, ok := cleanSegment(sent.Text[match[4]:match[5]], match[4]); ok {
		facts = append(facts, ctx.fact("entity.detail", sentIdx, sent.Start+seg.start, sent.Start+seg.end,
			[]string{focus}, seg.text, "", "pattern:possessive-subject", .6))
	}
	if tail := featureTailRe.FindStringSubmatchIndex(sent.Text); tail != nil {
		if seg, ok := cleanSegment(sent.Text[tail[2]:tail[3]], tail[2]); ok {
			facts = append(facts, ctx.fact("entity.detail", sentIdx, sent.Start+seg.start, sent.Start+seg.end,
				[]string{focus}, seg.text, "", "pattern:possessive-subject", .6))
		}
	}
	return facts
}

// fragmentDetails binds a verbless fragment's segments to the focus entity.
func fragmentDetails(ctx *chapterContext, sentIdx int, focus string) []types.Fact {
	sent := ctx.sents[sentIdx]
	var facts []types.Fact
	for _, seg := range splitSegments(sent.Text, 0, false) {
		facts = append(facts, ctx.fact("entity.detail", sentIdx, sent.Start+seg.start, sent.Start+seg.end,
			[]string{focus}, seg.text, "fragment", "fragment:focus", .55))
	}
	return facts
}

// aliasFacts resolves an explicit former name against the focus. A sentence
// with roster characters in it keeps its "they" for the characters.
func aliasFacts(ctx *chapterContext, sentIdx int, focus string) []types.Fact {
	sent := ctx.sents[sentIdx]
	if len(ctx.mentions[sentIdx]) > 0 {
		return nil
	}
	match := formerNameRe.FindStringSubmatchIndex(sent.Text)
	if match == nil {
		return nil
	}
	name := sent.Text[match[2]:match[3]]
	return []types.Fact{ctx.fact("entity.alias", sentIdx, sent.Start+match[2], sent.Start+match[3],
		[]string{focus}, name, "former-name", "anaphora:pronoun", .65)}
}

// predicationDetails turns the trailing clauses of a place predication
// sentence into descriptors of the predicated place.
func predicationDetails(ctx *chapterContext, sentIdx int, proper []types.Fact) []types.Fact {
	if len(proper) == 0 {
		return nil
	}
	sent := ctx.sents[sentIdx]
	match := placePredicationRe.FindStringSubmatchIndex(sent.Text)
	if match == nil {
		return nil
	}
	subject := ""
	for _, fact := range proper {
		if fact.StartOffset == sent.Start+match[2] {
			subject = fact.Object
			break
		}
	}
	if subject == "" {
		return nil
	}
	var facts []types.Fact
	for _, seg := range splitSegments(sentenceClause(sent.Text[match[1]:]), match[1], true) {
		facts = append(facts, ctx.fact("entity.detail", sentIdx, sent.Start+seg.start, sent.Start+seg.end,
			[]string{subject}, seg.text, "", "pattern:predication", .6))
	}
	return facts
}

// segment is one descriptor candidate with sentence-relative offsets.
type segment struct {
	text       string
	start, end int
}

// splitSegments cuts a descriptive span on commas, "and", "with" (and "in"
// for predication tails, where locatives carry descriptors) into cleaned
// descriptor segments.
func splitSegments(text string, base int, splitIn bool) []segment {
	re := segmentSplitRe
	if splitIn {
		re = segmentSplitInRe
	}
	var segs []segment
	prev := 0
	cuts := append(re.FindAllStringIndex(text, -1), []int{len(text), len(text)})
	for _, cut := range cuts {
		if raw := text[prev:cut[0]]; strings.TrimSpace(raw) != "" {
			if seg, ok := cleanSegment(raw, base+prev); ok {
				segs = append(segs, seg)
			}
		}
		prev = cut[1]
	}
	return segs
}

// cleanSegment trims a raw segment to its descriptor core, or rejects it.
func cleanSegment(raw string, start int) (segment, bool) {
	lead := len(raw) - len(strings.TrimLeft(raw, " \t"))
	start += lead
	text := strings.TrimRight(raw[lead:], " \t.,;:!?'\"’”—–")
	for {
		word, rest, found := strings.Cut(text, " ")
		if !found || !segmentLeadDrop[strings.ToLower(word)] {
			break
		}
		cutLen := len(text) - len(strings.TrimLeft(rest, " "))
		start += cutLen
		text = text[cutLen:]
	}
	words := strings.Fields(text)
	if len(words) < 2 || len(words) > 10 {
		return segment{}, false // one word is noise, eleven is a clause
	}
	if segmentBadLead[strings.ToLower(words[0])] {
		return segment{}, false
	}
	hasLetter := false
	for _, r := range text {
		if unicode.IsLetter(r) {
			hasLetter = true
			break
		}
	}
	if !hasLetter {
		return segment{}, false
	}
	return segment{text: text, start: start, end: start + len(text)}, true
}
