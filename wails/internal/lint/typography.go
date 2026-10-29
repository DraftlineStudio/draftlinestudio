package lint

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// Words that open with an elided syllable, so a leading straight quote is an
// apostrophe (’em), not an opening single quote (‘em).
var leadingElisions = map[string]bool{
	"em": true, "tis": true, "twas": true, "til": true, "till": true,
	"cause": true, "bout": true, "round": true, "sup": true, "n": true,
	"cept": true, "fore": true, "neath": true, "gainst": true,
}

var (
	latinRunPattern  = regexp.MustCompile(`^\p{Latin}+`)
	ellipsisPattern  = regexp.MustCompile(`\.{3,}`)
	hyphenRunPattern = regexp.MustCompile(`-{2,}`)
	spaceRunPattern  = regexp.MustCompile(` {2,}`)
	spaceBeforePunct = regexp.MustCompile(`([ \t]+)[,;:!?]`)
)

func isLatinRune(r rune) bool {
	return unicode.Is(unicode.Latin, r)
}

func isQuoteOpenerContext(r rune) bool {
	return unicode.IsSpace(r) || strings.ContainsRune("([{—–-", r)
}

// addStraightQuotes gives each straight mark the curly direction its context
// implies. Typed quotes convert as you write (the Typography extension), but
// pasted and imported prose arrives with straight ones.
func addStraightQuotes(issues *[]issue, text string) {
	for i := 0; i < len(text); i++ {
		ch := text[i]
		if ch != '"' && ch != '\'' {
			continue
		}
		prev, hasPrev := runeBefore(text, i)
		next, hasNext := runeAt(text, i+1)

		var fix string
		switch {
		case ch == '"':
			if !hasPrev || isQuoteOpenerContext(prev) {
				fix = "“"
			} else {
				fix = "”"
			}
		case hasPrev && (isLatinRune(prev) || (prev >= '0' && prev <= '9')):
			// Inside or after a word: an apostrophe or a closing quote — the same
			// character either way (don’t, dogs’, ‘like that’).
			fix = "’"
		case hasNext && next >= '0' && next <= '9':
			fix = "’" // ’90s
		case hasNext && isLatinRune(next):
			word := latinRunPattern.FindString(text[i+1:])
			if leadingElisions[strings.ToLower(word)] {
				fix = "’"
			} else {
				fix = "‘"
			}
		default:
			fix = "’"
		}
		*issues = append(*issues, issue{
			rule: "straight-quote", kind: "style",
			from: i, to: i + 1,
			message:      fmt.Sprintf("Typeset prose uses curly quotes (%s).", fix),
			replacements: []string{fix},
		})
	}
}

func addSpacingIssues(issues *[]issue, text string) {
	// Runs of spaces between words. A space before closing punctuation is its
	// own rule below, so it is excluded here rather than flagged twice.
	for _, loc := range spaceRunPattern.FindAllStringIndex(text, -1) {
		prev, hasPrev := runeBefore(text, loc[0])
		if !hasPrev || unicode.IsSpace(prev) {
			continue
		}
		next, hasNext := runeAt(text, loc[1])
		if !hasNext || unicode.IsSpace(next) || strings.ContainsRune(",;:!?", next) {
			continue
		}
		*issues = append(*issues, issue{
			rule: "double-space", kind: "style",
			from: loc[0], to: loc[1],
			message:      "Extra space.",
			replacements: []string{" "},
		})
	}

	// A space before a comma, colon, or end mark. Periods are left alone so a
	// spaced ellipsis (. . .) stays legal.
	for _, loc := range spaceBeforePunct.FindAllStringSubmatchIndex(text, -1) {
		*issues = append(*issues, issue{
			rule: "space-before-punctuation", kind: "style",
			from: loc[2], to: loc[3],
			message:      "Punctuation sits against the word before it.",
			replacements: []string{""},
		})
	}
}

func addTypographyIssues(issues *[]issue, text string) {
	addMatches(issues, text, ellipsisPattern, "ellipsis", "style",
		fixed("Use an ellipsis character (…)."), fixed("…"))
	// Two typed hyphens standing for a dash. Three or more is a rule or
	// divider and stays alone.
	for _, loc := range hyphenRunPattern.FindAllStringIndex(text, -1) {
		if loc[1]-loc[0] != 2 {
			continue
		}
		*issues = append(*issues, issue{
			rule: "double-hyphen", kind: "style",
			from: loc[0], to: loc[1],
			message:      "Use an em dash (—).",
			replacements: []string{"—"},
		})
	}
	addStraightQuotes(issues, text)
}
