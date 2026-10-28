package plotwalk

import (
	"regexp"
	"strings"
	"unicode"
)

// Cue lexicons, seeded from internal/indexing/evidence.go and
// internal/continuity but owned here: evidence stays frozen for backward
// compatibility while these evolve with the ledger.

var (
	transitionCueRe = regexp.MustCompile(`(?i)\b(arriv(?:ed|es|ing)|enter(?:ed|s|ing)?|return(?:ed|s|ing)?|stepp?(?:ed|s|ing)\s+(?:in|into|inside|through)|walk(?:ed|s|ing)\s+(?:in|into|inside|through)|burst\s+(?:in|into|through)|came\s+(?:in|into|inside|through)|join(?:ed|s|ing))\b`)

	// "left" alone is too ambiguous (left hand, turned left); it only reads
	// as an exit with a departure object.
	exitCueRe = regexp.MustCompile(`(?i)\b(depart(?:ed|s|ing)?|exit(?:ed|s|ing)?|escap(?:ed|es|ing)|fled|storm(?:ed|s|ing)\s+(?:out|off)|walk(?:ed|s|ing)\s+(?:out|away|off)|slipp?(?:ed|ing)\s+(?:out|away)|left\s+(?:the|for|them|him|her|without))\b`)

	clockRe   = regexp.MustCompile(`\b(\d{1,2}):(\d{2})(?:\s*([ap])\.?\s*m\.?)?\b`)
	daypartRe = regexp.MustCompile(`(?i)\b(morning|afternoon|evening|night|midnight|noon|dawn|dusk|sunrise|sunset|tonight|today|tomorrow|yesterday)\b`)

	relativeTimeRe = regexp.MustCompile(`(?i)\b((?:a|an|one|two|three|four|five|six|seven|eight|nine|ten|several|few|\d+)\s+(?:minutes?|hours?|days?|weeks?|months?|years?)\s+(?:later|earlier|ago|before|after(?:ward|wards)?)|(?:later|earlier)\s+that\s+(?:morning|afternoon|evening|night|day)|the\s+(?:next|previous|following)\s+(?:morning|afternoon|evening|night|day|week|month|year))\b`)

	ageRe            = regexp.MustCompile(`(?i)\b(\d{1,3})[- ]year[- ]old\b`)
	firstPersonAgeRe = regexp.MustCompile(`(?i)\bI\s*(?:['’]m|\s+am|\s+was)\s+(\d{1,3})\b`)
	ageUnitAfterRe   = regexp.MustCompile(`(?i)^\s*(minutes?|hours?|days?|weeks?|months?|miles?|feet|meters?|percent|pounds?|kilos?|dollars?|blocks?|steps?)\b`)

	colorRe      = regexp.MustCompile(`(?i)\b(amber|auburn|black|blond|blonde|blue|brown|chestnut|gray|grey|green|hazel|red|silver|white|violet)\b`)
	handednessRe = regexp.MustCompile(`(?i)\b(left|right)[- ]handed\b`)

	injuryCueRe = regexp.MustCompile(`(?i)\b(shot|stabbed|struck|wounded|grazed|slashed|pierced|gashed|bruised|broken?|fractured|sprained|burned|burnt|bitten|torn|dislocated|shattered)\b`)
	bodyPartRe  = regexp.MustCompile(`(?i)\b((?:left|right)\s+)?(shoulder|arm|leg|hand|knee|chest|head|face|rib|ribs|thigh|ankle|wrist|back|hip|foot|eye|neck|stomach|gut|jaw|temple|cheek|elbow|forearm|calf|shin|side)\b`)

	knowledgeLearnRe = regexp.MustCompile(`(?i)\b(?:learn(?:ed|t|s|ing)?|discover(?:ed|s|ing)?|found\s+out|realiz(?:ed|es|ing)|notic(?:ed|es|ing)|recogniz(?:ed|es|ing)|became\s+aware)\b`)
	knowledgeKnowRe  = regexp.MustCompile(`(?i)\b(?:knows?|knew|underst(?:ood|ands?)|remembers?|remembered|believes?|believed|suspects?|suspected|is\s+aware|was\s+aware|were\s+aware)\b`)
	knowledgeShareRe = regexp.MustCompile(`(?i)\b(?:tells?|told|informs?|informed|warns?|warned|explains?|explained|reveals?|revealed|shares?|shared|admits?|admitted|confess(?:es|ed)?|withholds?|withheld)\b`)
	negationBeforeRe = regexp.MustCompile(`(?i)\b(?:didn['’]t|did\s+not|doesn['’]t|does\s+not|don['’]t|do\s+not|couldn['’]t|could\s+not|can['’]t|cannot|never|not)\s*$`)
)

// wordToken is one word with its byte offsets in the scanned text.
type wordToken struct {
	word  string
	lower string
	start int
	end   int
}

// tokenizeWords splits text into letter/apostrophe word tokens with offsets.
func tokenizeWords(text string) []wordToken {
	var tokens []wordToken
	start := -1
	flush := func(end int) {
		if start < 0 {
			return
		}
		word := text[start:end]
		tokens = append(tokens, wordToken{word: word, lower: strings.ToLower(word), start: start, end: end})
		start = -1
	}
	for i, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '\'' || r == '’' {
			if start < 0 {
				start = i
			}
			continue
		}
		flush(i)
	}
	flush(len(text))
	return tokens
}
