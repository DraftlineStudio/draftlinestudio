package plotwalk

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Usage-context checks exported to the entity detector: how prose treats a
// name is better evidence of what it is than the shape of the name itself.
// A pub called O'Callaghan's carries a person-shaped surname and a
// possessive; only its usage — "at O'Callaghan's", "O'Callaghan's sat just
// off the corner" — proves it is a place.

var (
	// A locative preposition (plus optional article) directly before the
	// name, or a motion verb with bare "to" ("walked to RocBar").
	locativeBeforeRe = regexp.MustCompile(`(?i)\b(?:in|into|inside|at|near|outside|behind|beyond|toward|towards|within|off|across\s+from|(?:` + motionVerbs + `)(?:\s+(?:back|over|down|up|straight|out))?\s+to)\s+(?:the\s+|a\s+|an\s+)?$`)

	// Perception and gesture verbs make "at" aim at a person, not a place
	// ("glared at Mara"). Checked against the word before the preposition.
	aimedVerbRe = regexp.MustCompile(`(?i)\b(look(?:ed|s|ing)?|glanc(?:ed|es|ing)|glar(?:ed|es|ing)|star(?:ed|es|ing)|smil(?:ed|es|ing)|grinn(?:ed|ing)|grins?|frown(?:ed|s|ing)?|point(?:ed|s|ing)?|gestur(?:ed|es|ing)|nodd(?:ed|ing)|nods?|wink(?:ed|s|ing)?|shout(?:ed|s|ing)?|yell(?:ed|s|ing)?|bark(?:ed|s|ing)?|laugh(?:ed|s|ing)?|swor[en]|swears?|aim(?:ed|s|ing)?|wav(?:ed|es|ing)|snapp(?:ed|ing)|snaps?)\s+(?:back\s+|up\s+|down\s+|over\s+)?$`)

	// Place predication directly after the name: what buildings do.
	predicationAfterRe = regexp.MustCompile(`(?i)^\s*(?:had\s+)?(sat|stood|loomed|sprawled|nestled|squatted|occupied|hunched)\b`)

	// tailWordRe: the first word after a possessive name span.
	tailWordRe = regexp.MustCompile(`^\s*([\pL'’-]+)`)
)

// phraseFinalWords can follow a phrase-final possessive ("dinner at Mara's
// after dark"): prepositions, subordinators, auxiliaries, and time adverbs.
// A lowercase word outside this set is a noun phrase the possessive governs
// ("Mara's coat"), which defeats the elided-place reading.
var phraseFinalWords = map[string]bool{
	"about": true, "above": true, "across": true, "after": true, "against": true,
	"along": true, "amid": true, "among": true, "and": true, "around": true,
	"as": true, "at": true, "because": true, "before": true, "behind": true,
	"below": true, "beneath": true, "beside": true, "between": true, "beyond": true,
	"but": true, "by": true, "down": true, "during": true, "except": true,
	"for": true, "from": true, "if": true, "in": true, "inside": true,
	"into": true, "like": true, "near": true, "nor": true, "of": true,
	"off": true, "on": true, "onto": true, "or": true, "out": true,
	"outside": true, "over": true, "past": true, "since": true, "so": true,
	"than": true, "that": true, "though": true, "through": true, "throughout": true,
	"till": true, "to": true, "toward": true, "towards": true, "under": true,
	"unless": true, "until": true, "up": true, "upon": true, "when": true,
	"whenever": true, "where": true, "while": true, "with": true, "within": true,
	"without": true, "yet": true,
	"am": true, "are": true, "be": true, "been": true, "being": true,
	"can": true, "could": true, "did": true, "do": true, "does": true,
	"had": true, "has": true, "have": true, "is": true, "may": true,
	"might": true, "must": true, "seemed": true, "seems": true, "should": true,
	"was": true, "were": true, "will": true, "would": true,
	"again": true, "ago": true, "already": true, "always": true, "anyway": true,
	"earlier": true, "instead": true, "just": true, "later": true, "never": true,
	"now": true, "often": true, "once": true, "sometimes": true, "soon": true,
	"still": true, "then": true, "today": true, "tomorrow": true, "tonight": true,
	"too": true, "twice": true, "usually": true, "yesterday": true,
	"he": true, "she": true, "they": true, "we": true, "it": true,
}

// possessiveSpan reports whether a name span carries its own possessive.
func possessiveSpan(span string) bool {
	return strings.HasSuffix(span, "'s") || strings.HasSuffix(span, "’s")
}

// possessiveGovernsObject reports whether the text after a possessive name
// span starts a noun phrase the possessive governs that is not itself a
// place: "Mara's coat" defeats the elided-place reading, while "Mara's coat
// store" and "at Mara's after dark" do not.
func possessiveGovernsObject(after string) bool {
	if possessiveTailPlaceRe.MatchString(after) {
		return false
	}
	match := tailWordRe.FindStringSubmatch(after)
	if match == nil {
		return false
	}
	first, _ := utf8.DecodeRuneInString(match[1])
	if !unicode.IsLower(first) {
		return false
	}
	return !phraseFinalWords[strings.ToLower(match[1])]
}

// prefixWindow returns the tail of text[:start] holding the last few words,
// cut on a word boundary, so the end-anchored context regexes stay O(1) per
// mention instead of rescanning the whole chapter prefix.
func prefixWindow(text string, start int) string {
	from := start - 80
	if from <= 0 {
		return text[:start]
	}
	window := text[from:start]
	if cut := strings.IndexAny(window, " \t\n"); cut >= 0 {
		return window[cut:]
	}
	return window
}

// PlaceContext reports whether the text around a name span (byte offsets,
// end past any possessive suffix) uses the name as a place.
func PlaceContext(text string, start, end int) bool {
	if start < 0 || end > len(text) || start >= end {
		return false
	}
	window := prefixWindow(text, start)
	if match := locativeBeforeRe.FindStringIndex(window); match != nil {
		if !aimedVerbRe.MatchString(window[:match[0]]) &&
			(!possessiveSpan(text[start:end]) || !possessiveGovernsObject(text[end:])) {
			return true
		}
	}
	after := text[end:]
	if match := predicationAfterRe.FindStringIndex(after); match != nil {
		// The verb needs a spatial anchor — a locative reaching a place
		// noun, a state adjective, or a preposition aimed at a pronoun — or
		// "The Anchor sat heavily in his memory" style metaphor slips through.
		clause := after[match[1]:]
		if cut := strings.IndexAny(clause, ".!?\n"); cut >= 0 {
			clause = clause[:cut]
		}
		if predicationClause(clause) {
			return true
		}
	}
	return false
}
