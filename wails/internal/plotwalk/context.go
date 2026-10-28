package plotwalk

import (
	"regexp"
	"strings"
)

// Usage-context checks exported to the entity detector: how prose treats a
// name is better evidence of what it is than the shape of the name itself.
// A pub called O'Callaghan's carries a person-shaped surname and a
// possessive; only its usage — "at O'Callaghan's", "O'Callaghan's sat just
// off the corner" — proves it is a place.

var (
	// A locative preposition (plus optional article) directly before the name.
	locativeBeforeRe = regexp.MustCompile(`(?i)\b(in|into|inside|at|near|outside|behind|beyond|toward|towards|within|off|across\s+from)\s+(?:the\s+|a\s+|an\s+)?$`)

	// Perception and gesture verbs make "at" aim at a person, not a place
	// ("glared at Mara"). Checked against the word before the preposition.
	aimedVerbRe = regexp.MustCompile(`(?i)\b(look(?:ed|s|ing)?|glanc(?:ed|es|ing)|glar(?:ed|es|ing)|star(?:ed|es|ing)|smil(?:ed|es|ing)|grinn(?:ed|ing)|grins?|frown(?:ed|s|ing)?|point(?:ed|s|ing)?|gestur(?:ed|es|ing)|nodd(?:ed|ing)|nods?|wink(?:ed|s|ing)?|shout(?:ed|s|ing)?|yell(?:ed|s|ing)?|bark(?:ed|s|ing)?|laugh(?:ed|s|ing)?|swor[en]|swears?|aim(?:ed|s|ing)?|wav(?:ed|es|ing)|snapp(?:ed|ing)|snaps?)\s+(?:back\s+|up\s+|down\s+|over\s+)?$`)

	// Place predication directly after the name: what buildings do.
	predicationAfterRe = regexp.MustCompile(`(?i)^\s*(?:had\s+)?(sat|stood|loomed|sprawled|nestled|squatted|occupied|hunched)\b`)
)

// PlaceContext reports whether the text around a name span (byte offsets,
// end past any possessive suffix) uses the name as a place.
func PlaceContext(text string, start, end int) bool {
	if start < 0 || end > len(text) || start >= end {
		return false
	}
	if match := locativeBeforeRe.FindStringIndex(text[:start]); match != nil {
		if !aimedVerbRe.MatchString(text[:start][:match[0]]) {
			return true
		}
	}
	after := text[end:]
	if match := predicationAfterRe.FindStringIndex(after); match != nil {
		// The verb needs a locative nearby, or "The Anchor sat heavily in
		// his memory" style metaphor slips through.
		clause := after[match[1]:]
		if cut := strings.IndexAny(clause, ".!?\n"); cut >= 0 {
			clause = clause[:cut]
		}
		if placeClauseRe.MatchString(clause) {
			return true
		}
	}
	return false
}
