package dialogue

import (
	"regexp"
	"strings"
)

// structuralTagSpeaker recognizes dialogue tags by SYNTAX instead of verb
// vocabulary. A quote that closes on a comma followed by a leading name and
// a predicate is a tag whatever the verb ("…," Varga ventured.), and a
// possessive voice subject is an utterance by grammar ("…!" Varga's voice
// crackled.) — a voice can only speak.
func structuralTagSpeaker(text string, sentStart int, quotedRanges [][2]int, matchers []matcher) string {
	for _, r := range quotedRanges {
		start, end := r[0]-sentStart, r[1]-sentStart
		if start < 0 || end > len(text) || end <= start {
			continue
		}
		quoted := text[start:end]
		after := strings.TrimLeft(text[end:], " \t")
		hits := findRosterHits(after, matchers)
		if len(hits) == 0 || hits[0].index != 0 {
			continue
		}
		key := hits[0].key
		rest := after[hits[0].length:]
		if voiceSubjectRe.MatchString(rest) {
			return key
		}
		if commaCloseRe.MatchString(quoted) && predicateAfterRe.MatchString(rest) {
			return key
		}
	}
	// Inverted comma-form: "…," ventured Varga.
	for _, r := range quotedRanges {
		start, end := r[0]-sentStart, r[1]-sentStart
		if start < 0 || end > len(text) || end <= start || !commaCloseRe.MatchString(text[start:end]) {
			continue
		}
		after := strings.TrimLeft(text[end:], " 	")
		m := invertedLeadRe.FindString(after)
		if m == "" {
			continue
		}
		hits := findRosterHits(after[len(m):], matchers)
		if len(hits) > 0 && hits[0].index == 0 {
			return hits[0].key
		}
	}
	return ""
}

// invertedLeadRe is the lowercase verb of an inverted tag before its name.
var invertedLeadRe = regexp.MustCompile(`^\p{Ll}[\w'’]*\s+`)

var (
	// The quote's own text ends on a comma before its closing mark.
	commaCloseRe = regexp.MustCompile(`,\s*[\x{201D}"']$`)
	// A lowercase predicate follows the name — "Varga ventured", never
	// "Varga." ending the paragraph or "Varga Quill" starting a list.
	predicateAfterRe = regexp.MustCompile(`^\s+\p{Ll}`)
	// The name owns the voice doing the uttering.
	voiceSubjectRe = regexp.MustCompile(`^[\x{2019}']s\s+voice\b`)
)

// structuralPronounTag recognizes a comma-form pronoun tag by syntax alone
// ("…," he ventured.).
func structuralPronounTag(text string, sentStart int, quotedRanges [][2]int) pronounIdx {
	for _, r := range quotedRanges {
		start, end := r[0]-sentStart, r[1]-sentStart
		if start < 0 || end > len(text) || end <= start {
			continue
		}
		if !commaCloseRe.MatchString(text[start:end]) {
			continue
		}
		after := strings.TrimLeft(text[end:], " \t")
		if m := pronounPredicateRe.FindStringSubmatch(after); m != nil {
			return pronounOf(m[1])
		}
	}
	return pronounNone
}

var pronounPredicateRe = regexp.MustCompile(`^(he|she|they)\s+\p{Ll}`)
