package lint

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// issue is a detection with byte offsets into the analyzed text; offsets are
// rewritten to UTF-16 code units at the response boundary.
type issue struct {
	rule         string
	kind         string // "grammar" | "style"
	from         int
	to           int
	message      string
	replacements []string
}

func preserveInitialCase(replacement, source string) string {
	first, _ := utf8.DecodeRuneInString(source)
	if first == utf8.RuneError || unicode.ToUpper(first) != first {
		return replacement
	}
	r, size := utf8.DecodeRuneInString(replacement)
	return string(unicode.ToUpper(r)) + replacement[size:]
}

func capitalizeFirst(word string) string {
	r, size := utf8.DecodeRuneInString(word)
	return string(unicode.ToUpper(r)) + word[size:]
}

func groupText(text string, loc []int, group int) string {
	start, end := loc[2*group], loc[2*group+1]
	if start < 0 {
		return ""
	}
	return text[start:end]
}

// addMatches appends one issue per pattern match, spanning the whole match.
func addMatches(issues *[]issue, text string, pattern *regexp.Regexp, rule, kind string,
	message func(text string, loc []int) string, replacement func(text string, loc []int) string) {
	for _, loc := range pattern.FindAllStringSubmatchIndex(text, -1) {
		next := replacement(text, loc)
		var reps []string
		if next != "" {
			reps = []string{preserveInitialCase(next, text[loc[0]:loc[1]])}
		}
		*issues = append(*issues, issue{
			rule: rule, kind: kind, from: loc[0], to: loc[1],
			message: message(text, loc), replacements: reps,
		})
	}
}

func fixed(s string) func(string, []int) string {
	return func(string, []int) string { return s }
}

// isWordByte reports whether r counts as \w for the ASCII word boundaries the
// original patterns relied on.
func isWordRune(r rune) bool {
	return r == '_' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

func runeBefore(text string, i int) (rune, bool) {
	if i <= 0 {
		return 0, false
	}
	r, _ := utf8.DecodeLastRuneInString(text[:i])
	return r, true
}

func runeAt(text string, i int) (rune, bool) {
	if i >= len(text) {
		return 0, false
	}
	r, _ := utf8.DecodeRuneInString(text[i:])
	return r, true
}

// ── Sentence capitalization ──────────────────────────────────────────────────

// Words a period can follow mid-sentence, so the lower-case word after them
// is not a sentence start. Single letters (initials, i.e., p.m.) are skipped
// separately.
var abbreviationBeforePeriod = map[string]bool{
	"mr": true, "mrs": true, "ms": true, "dr": true, "st": true, "vs": true,
	"etc": true, "jr": true, "sr": true, "prof": true, "capt": true,
	"sgt": true, "lt": true, "col": true, "gen": true, "rev": true,
	"hon": true, "no": true, "vol": true, "ch": true, "pp": true,
	"approx": true, "dept": true, "inc": true, "ltd": true, "co": true,
	"ave": true, "blvd": true, "rd": true, "mt": true,
}

// A lower-case letter opening the text or following a sentence-ending mark
// and whitespace. Dialogue tags ("Run!" she yelled) stay legal because the
// closing quote sits between the mark and the tag.
var (
	sentenceStartPattern = regexp.MustCompile(`(^\s*|[.!?]\s+)(\p{Ll})`)
	sentenceWordPattern  = regexp.MustCompile(`^[\p{Latin}\p{N}'’‘ʼ＇]+`)
	upperOrDigitPattern  = regexp.MustCompile(`[\p{Lu}\p{N}]`)
	trailingLatinPattern = regexp.MustCompile(`\p{Latin}+$`)
	iContractionPattern  = regexp.MustCompile(`^i['’‘ʼ＇]`)
)

func addSentenceCapitalization(issues *[]issue, text string) {
	for _, loc := range sentenceStartPattern.FindAllStringSubmatchIndex(text, -1) {
		lead := groupText(text, loc, 1)
		if strings.HasPrefix(lead, ".") {
			if prev, ok := runeBefore(text, loc[0]); ok && prev == '.' {
				continue // ellipsis, a legal pause
			}
			if before := trailingLatinPattern.FindString(text[:loc[0]]); before != "" {
				if utf8.RuneCountInString(before) == 1 || abbreviationBeforePeriod[strings.ToLower(before)] {
					continue
				}
			}
		}
		from := loc[4]
		word := sentenceWordPattern.FindString(text[from:])
		if word == "" {
			word = groupText(text, loc, 2)
		}
		// Leave camel-case brands (iPhone) and alphanumerics (mp3) alone, and
		// leave the pronoun, bare or contracted (i, i'm), to the rule that names
		// it. An apostrophe-less contraction (im, dont) defers too: the missing
		// apostrophe is the real error, and "Im" is no fix at all.
		_, headSize := utf8.DecodeRuneInString(word)
		if upperOrDigitPattern.MatchString(word[headSize:]) || word == "i" || iContractionPattern.MatchString(word) {
			continue
		}
		if _, ok := apostropheLessContractions[strings.ToLower(word)]; ok {
			continue
		}
		*issues = append(*issues, issue{
			rule: "sentence-capitalization", kind: "grammar",
			from: from, to: from + len(word),
			message:      "Sentences begin with a capital letter.",
			replacements: []string{capitalizeFirst(word)},
		})
	}
}

// ── Missing apostrophes ──────────────────────────────────────────────────────

// Contractions typed without their apostrophe. Only forms that are not
// themselves words belong here — cant, wont, ill, hell, shell, wed, and were
// all mean something bare — except that "im" and "ive" are in the SCOWL
// dictionaries, so this rule is the only thing standing between them and a
// clean page. "its" and sentence-opening "were" get their own rules below.
var apostropheLessContractions = map[string]string{
	"im": "I’m", "ive": "I’ve",
	"youre": "you’re", "youd": "you’d", "youll": "you’ll", "youve": "you’ve",
	"theyre": "they’re", "theyd": "they’d", "theyll": "they’ll", "theyve": "they’ve",
	"weve": "we’ve", "hes": "he’s", "shes": "she’s",
	"dont": "don’t", "doesnt": "doesn’t", "didnt": "didn’t",
	"isnt": "isn’t", "wasnt": "wasn’t", "werent": "weren’t", "arent": "aren’t",
	"aint": "ain’t", "hasnt": "hasn’t", "havent": "haven’t", "hadnt": "hadn’t",
	"couldnt": "couldn’t", "wouldnt": "wouldn’t", "shouldnt": "shouldn’t",
	"mustnt": "mustn’t", "neednt": "needn’t",
	"whos": "who’s", "whats": "what’s", "wheres": "where’s",
	"theres": "there’s", "thats": "that’s", "heres": "here’s",
}

var apostropheLessPattern = func() *regexp.Regexp {
	keys := make([]string, 0, len(apostropheLessContractions))
	for key := range apostropheLessContractions {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return regexp.MustCompile(`(?i)\b(?:` + strings.Join(keys, "|") + `)\b`)
}()

func addApostropheLessContractions(issues *[]issue, text string) {
	for _, loc := range apostropheLessPattern.FindAllStringIndex(text, -1) {
		match := text[loc[0]:loc[1]]
		// All caps is an acronym or shouting (IM, DONT WALK), not a contraction.
		if utf8.RuneCountInString(match) > 1 && match == strings.ToUpper(match) {
			continue
		}
		fix := apostropheLessContractions[strings.ToLower(match)]
		*issues = append(*issues, issue{
			rule: "missing-apostrophe", kind: "grammar",
			from: loc[0], to: loc[1],
			message:      fmt.Sprintf("Missing apostrophe: “%s.”", fix),
			replacements: []string{preserveInitialCase(fix, match)},
		})
	}
}

// ── its versus it’s ──────────────────────────────────────────────────────────

// -ing words that are commonly nouns after a possessive (its opening, its
// sting, its thing), so "its" before them proves nothing. Plurals (workings,
// surroundings) never match the pattern's ing\b and need no entry.
var ingNouns = map[string]bool{
	"thing": true, "king": true, "ring": true, "wing": true, "string": true,
	"spring": true, "sting": true, "sibling": true, "darling": true,
	"duckling": true, "dumpling": true, "ceiling": true, "evening": true,
	"morning": true, "inning": true, "lightning": true, "opening": true,
	"ending": true, "beginning": true, "meaning": true, "making": true,
	"timing": true, "bidding": true, "calling": true, "footing": true,
	"standing": true, "undoing": true, "coming": true, "passing": true,
	"landing": true, "heading": true, "housing": true, "casing": true,
	"lining": true, "setting": true, "warning": true, "building": true,
	"painting": true, "drawing": true, "writing": true, "wedding": true,
	"clothing": true, "feeling": true, "offering": true, "blessing": true,
	"crossing": true, "dressing": true, "railing": true, "handwriting": true,
}

const itsMessage = "“Its” is the possessive. For “it is,” write “it’s.”"

var itsIngPattern = regexp.MustCompile(`(?i)\bits\s+(\p{Latin}+ing)\b`)

func addItsIngConfusion(issues *[]issue, text string) {
	// "its" before what reads as a verb (its raining there) is very
	// likely "it's." A gerund can also be a noun, so this is the softer style
	// tier; the determiner cases below are certain and stay grammar.
	for _, loc := range itsIngPattern.FindAllStringSubmatchIndex(text, -1) {
		if loc[1] < len(text) && text[loc[1]] == '-' {
			continue
		}
		if ingNouns[strings.ToLower(groupText(text, loc, 1))] {
			continue
		}
		*issues = append(*issues, issue{
			rule: "its-contraction", kind: "style",
			from: loc[0], to: loc[0] + 3,
			message:      itsMessage,
			replacements: []string{preserveInitialCase("it’s", text[loc[0]:loc[1]])},
		})
	}
}

// A possessive can never precede a determiner or these verb forms, so this
// tier is certain; the gerund case above is the style tier.
var itsDeterminerPattern = regexp.MustCompile(`(?i)\b(its)\s+(?:a|an|the|been|not|gonna|gotta)\b`)

func addItsDeterminerConfusion(issues *[]issue, text string) {
	for _, loc := range itsDeterminerPattern.FindAllStringSubmatchIndex(text, -1) {
		if loc[1] < len(text) && text[loc[1]] == '-' {
			continue
		}
		its := groupText(text, loc, 1)
		*issues = append(*issues, issue{
			rule: "its-contraction", kind: "grammar",
			from: loc[2], to: loc[3],
			message:      itsMessage,
			replacements: []string{preserveInitialCase("it’s", its)},
		})
	}
}

// ── Dialogue tag punctuation ─────────────────────────────────────────────────

// Speech verbs that mark a dialogue tag. Kept to verbs that rarely open an
// unrelated sentence directly after a quote.
const speechVerbs = `said|asked|replied|answered|whispered|shouted|yelled|called|muttered|murmured|snapped|quipped|added|continued|repeated|cried|screamed|croaked|groaned|growled|hissed|sighed|offered|agreed|admitted|insisted|warned|promised|teased|joked|laughed|chuckled|demanded|ordered|begged|pleaded|stammered|stuttered|mumbled|grumbled|barked|bellowed|hollered|drawled|countered|retorted|interjected|observed|noted|remarked|explained|suggested|mused|echoed|finished`

// When the verb takes an object, the words after the quote are their own
// sentence (He said nothing. She asked the guide.), not a tag.
var tagObjectFollowers = regexp.MustCompile(`(?i)^\s+(?:that|a|an|the|his|her|its|my|our|your|their|some|something|nothing|anything|everything|this|these|those|it|him|them|us|me|you|goodbye|hello|yes|no)\b`)

var lowercaseTagPronouns = map[string]bool{
	"He": true, "She": true, "They": true, "It": true, "We": true, "You": true,
}

var (
	periodTagPattern = regexp.MustCompile(`\.(["”])\s+(\p{Latin}+)\s+(` + speechVerbs + `)\b`)
	shoutTagPattern  = regexp.MustCompile(`([!?]["”])\s+(He|She|They|It|We|You)\s+(` + speechVerbs + `)\b`)
)

func addDialogueTagPunctuation(issues *[]issue, text string) {
	// A period closing a quote that a tag follows: "Leave it." Marcus said.
	// The period becomes a comma, and a bare pronoun loses its capital.
	for _, loc := range periodTagPattern.FindAllStringSubmatchIndex(text, -1) {
		if tagObjectFollowers.MatchString(text[loc[1]:]) {
			continue
		}
		speaker := groupText(text, loc, 2)
		if lowercaseTagPronouns[speaker] {
			speaker = strings.ToLower(speaker)
		}
		*issues = append(*issues, issue{
			rule: "dialogue-tag-punctuation", kind: "grammar",
			from: loc[0], to: loc[1],
			message:      "A dialogue tag follows, so the quote ends with a comma.",
			replacements: []string{"," + groupText(text, loc, 1) + " " + speaker + " " + groupText(text, loc, 3)},
		})
	}

	// The same tag after ! or ? keeps its mark but not the capital: "Run!" He
	// said. Names stay capitalized, so only bare pronouns are certain.
	for _, loc := range shoutTagPattern.FindAllStringSubmatchIndex(text, -1) {
		if tagObjectFollowers.MatchString(text[loc[1]:]) {
			continue
		}
		*issues = append(*issues, issue{
			rule: "dialogue-tag-punctuation", kind: "grammar",
			from: loc[0], to: loc[1],
			message:      "A dialogue tag continues the sentence, so the pronoun is lowercase.",
			replacements: []string{groupText(text, loc, 1) + " " + strings.ToLower(groupText(text, loc, 2)) + " " + groupText(text, loc, 3)},
		})
	}
}

// ── Capitalization after a comma ─────────────────────────────────────────────

// Adverbs that are never proper nouns, so a capital after a comma is a typo:
// "Relax, Just breathe."
var neverProperAfterComma = map[string]bool{
	"Just": true, "Very": true, "Really": true, "Quite": true, "Suddenly": true,
	"Maybe": true, "Perhaps": true, "Probably": true, "Actually": true,
	"Basically": true, "Honestly": true, "Seriously": true, "Literally": true,
	"Definitely": true, "Almost": true, "Nearly": true, "Barely": true,
	"Hardly": true, "Mostly": true, "Usually": true, "Finally": true,
	"Eventually": true, "Certainly": true, "Obviously": true,
	"Apparently": true, "Especially": true, "Gonna": true, "Gotta": true,
}

var commaCapitalPattern = regexp.MustCompile(`,\s+(\p{Lu}\p{Latin}+)\b`)

func addCommaCapitalization(issues *[]issue, text string) {
	for _, loc := range commaCapitalPattern.FindAllStringSubmatchIndex(text, -1) {
		word := groupText(text, loc, 1)
		if !neverProperAfterComma[word] {
			continue
		}
		*issues = append(*issues, issue{
			rule: "comma-capitalization", kind: "grammar",
			from: loc[2], to: loc[3],
			message:      "A sentence does not restart after a comma.",
			replacements: []string{strings.ToLower(word)},
		})
	}
}

// ── Were versus We’re ────────────────────────────────────────────────────────

var (
	werePattern     = regexp.MustCompile(`\bWere\s+(?:not|gonna)\b`)
	wereSentenceEnd = regexp.MustCompile(`[.!?]["”’']?\s+$`)
)

// wereOpensSentence reports whether position i reads as a sentence start:
// nothing but quotes and whitespace before it, a sentence-ending mark and
// whitespace, or an opening double quote directly ahead of it.
func wereOpensSentence(text string, i int) bool {
	if prev, ok := runeBefore(text, i); ok && (prev == '"' || prev == '“') {
		return true
	}
	opening := true
	for _, r := range text[:i] {
		if r != '"' && r != '“' && r != '‘' && r != '\'' && !unicode.IsSpace(r) {
			opening = false
			break
		}
	}
	if opening {
		return true
	}
	return wereSentenceEnd.MatchString(text[:i])
}

func addWereContraction(issues *[]issue, text string) {
	// "Were not" or "Were gonna" opening a sentence is "We’re" missing its
	// apostrophe; inside a sentence, bare "were" is an ordinary past tense.
	for _, loc := range werePattern.FindAllStringIndex(text, -1) {
		if !wereOpensSentence(text, loc[0]) {
			continue
		}
		*issues = append(*issues, issue{
			rule: "were-contraction", kind: "grammar",
			from: loc[0], to: loc[0] + len("Were"),
			message:      "This looks like “We’re” (we are).",
			replacements: []string{"We’re"},
		})
	}
}

// ── End-mark conflicts ───────────────────────────────────────────────────────

var endMarkPeriodPattern = regexp.MustCompile(`([!?])\.`)

func addConflictingEndMarks(issues *[]issue, text string) {
	// An exclamation or question mark followed by a period (enough!.) —
	// the stronger mark already ended the sentence. Ellipses stay legal.
	for _, loc := range endMarkPeriodPattern.FindAllStringSubmatchIndex(text, -1) {
		if loc[1] < len(text) && text[loc[1]] == '.' {
			continue
		}
		*issues = append(*issues, issue{
			rule: "conflicting-end-marks", kind: "grammar",
			from: loc[0], to: loc[1],
			message:      "One end mark is enough.",
			replacements: []string{groupText(text, loc, 1)},
		})
	}
}

// ── The pronoun I ────────────────────────────────────────────────────────────

var (
	iBeforePattern    = regexp.MustCompile(`[\p{Latin}\p{N}'’‘ʼ＇-]`)
	iContractionAfter = regexp.MustCompile(`^['’‘ʼ＇](?:m|ll|ve|d)\b`)
	iPunctuationAfter = regexp.MustCompile(`^[\s,;:!?)\]}"”’…]`)
	latinAfterIPeriod = regexp.MustCompile(`^\.\p{Latin}`)
)

func addPronounI(issues *[]issue, text string) {
	// A standalone lower-case i, bare or opening a contraction (i'm, i'll,
	// i've, i'd). The period check keeps i.e. and roman numerals in
	// references like i.x untouched; the hyphen guards keep i-beam whole.
	for i := 0; i < len(text); i++ {
		if text[i] != 'i' {
			continue
		}
		if prev, ok := runeBefore(text, i); ok && iBeforePattern.MatchString(string(prev)) {
			continue
		}
		rest := text[i+1:]
		follows := rest == "" ||
			iContractionAfter.MatchString(rest) ||
			iPunctuationAfter.MatchString(rest) ||
			(strings.HasPrefix(rest, ".") && !latinAfterIPeriod.MatchString(rest))
		if !follows {
			continue
		}
		*issues = append(*issues, issue{
			rule: "pronoun-i", kind: "grammar",
			from: i, to: i + 1,
			message:      "The pronoun “I” is always capitalized.",
			replacements: []string{"I"},
		})
	}
}

// ── Repeated words ───────────────────────────────────────────────────────────

var wordTokenPattern = regexp.MustCompile(`[A-Za-z]+(?:['’][A-Za-z]+)?`)

func allWhitespace(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsSpace(r) {
			return false
		}
	}
	return true
}

func addRepeatedWords(issues *[]issue, text string) {
	tokens := wordTokenPattern.FindAllStringIndex(text, -1)
	for i := 0; i+1 < len(tokens); i++ {
		first, second := tokens[i], tokens[i+1]
		if !allWhitespace(text[first[1]:second[0]]) {
			continue
		}
		if !strings.EqualFold(text[first[0]:first[1]], text[second[0]:second[1]]) {
			continue
		}
		if prev, ok := runeBefore(text, first[0]); ok && isWordRune(prev) {
			continue
		}
		if next, ok := runeAt(text, second[1]); ok && isWordRune(next) {
			continue
		}
		*issues = append(*issues, issue{
			rule: "repeated-word", kind: "grammar",
			from: second[0], to: second[1],
			message:      fmt.Sprintf("Repeated word “%s”.", text[first[0]:first[1]]),
			replacements: []string{""},
		})
		i++ // the pair is consumed; its second word starts no new pair
	}
}

// ── Article agreement ────────────────────────────────────────────────────────

var (
	articlePattern        = regexp.MustCompile(`(?i)\b(a|an)\s+([A-Za-z][A-Za-z'-]{2,})\b`)
	vowelStartPattern     = regexp.MustCompile(`^[aeiou]`)
	vowelExceptionPattern = regexp.MustCompile(`^(?:uni(?:[^n]|$)|use|user|usual|euro|one|once)`)
	silentHPattern        = regexp.MustCompile(`^(?:honest|honou?r|hour|heir)`)
)

func addArticleAgreement(issues *[]issue, text string) {
	for _, loc := range articlePattern.FindAllStringSubmatchIndex(text, -1) {
		article := groupText(text, loc, 1)
		current := strings.ToLower(article)
		noun := strings.ToLower(groupText(text, loc, 2))
		vowelSound := vowelStartPattern.MatchString(noun) && !vowelExceptionPattern.MatchString(noun)
		expected := "a"
		if vowelSound || silentHPattern.MatchString(noun) {
			expected = "an"
		}
		if current == expected {
			continue
		}
		*issues = append(*issues, issue{
			rule: "article-agreement", kind: "grammar",
			from: loc[0], to: loc[0] + len(current),
			message:      fmt.Sprintf("Use “%s” before “%s.”", expected, groupText(text, loc, 2)),
			replacements: []string{preserveInitialCase(expected, article)},
		})
	}
}

// ── Simple pattern rules ─────────────────────────────────────────────────────

var (
	modalOfPattern             = regexp.MustCompile(`(?i)\b(could|should|would|might|must)\s+of\b`)
	subjectVerbIPattern        = regexp.MustCompile(`\b(I)\s+is\b`)
	subjectVerbPluralPattern   = regexp.MustCompile(`(?i)\b(you|we|they)\s+is\b`)
	subjectVerbSingularPattern = regexp.MustCompile(`(?i)\b(he|she|it)\s+are\b`)
	doubleComparativePattern   = regexp.MustCompile(`(?i)\b(more\s+better|more\s+worse|most\s+best|most\s+worst)\b`)
	moreMostPrefixPattern      = regexp.MustCompile(`(?i)^(?:more|most)\s+`)
	irregardlessPattern        = regexp.MustCompile(`(?i)\birregardless\b`)
	repeatedPunctuationPattern = regexp.MustCompile(`!{2,}|\?{2,}`)
)

// analyzeGrammar runs every grammar and style rule and returns the issues
// unfiltered, sorted by position. Toggle filtering happens in the engine.
func analyzeGrammar(text string) []issue {
	if text == "" {
		return nil
	}
	var issues []issue

	addSentenceCapitalization(&issues, text)
	addApostropheLessContractions(&issues, text)
	addItsIngConfusion(&issues, text)
	addDialogueTagPunctuation(&issues, text)
	addCommaCapitalization(&issues, text)
	addItsDeterminerConfusion(&issues, text)
	addWereContraction(&issues, text)
	addConflictingEndMarks(&issues, text)
	addTypographyIssues(&issues, text)
	addSpacingIssues(&issues, text)
	addPronounI(&issues, text)
	addRepeatedWords(&issues, text)

	addMatches(&issues, text, modalOfPattern, "modal-of", "grammar",
		fixed("Use “have” after a modal verb."),
		func(text string, loc []int) string { return groupText(text, loc, 1) + " have" })
	addMatches(&issues, text, subjectVerbIPattern, "subject-verb-i", "grammar",
		fixed("“I” takes “am,” not “is.”"), fixed("I am"))
	addMatches(&issues, text, subjectVerbPluralPattern, "subject-verb-plural", "grammar",
		fixed("This subject takes “are,” not “is.”"),
		func(text string, loc []int) string { return groupText(text, loc, 1) + " are" })
	addMatches(&issues, text, subjectVerbSingularPattern, "subject-verb-singular", "grammar",
		fixed("This subject takes “is,” not “are.”"),
		func(text string, loc []int) string { return groupText(text, loc, 1) + " is" })
	addMatches(&issues, text, doubleComparativePattern, "double-comparative", "grammar",
		fixed("Avoid a double comparative or superlative."),
		func(text string, loc []int) string {
			return moreMostPrefixPattern.ReplaceAllString(text[loc[0]:loc[1]], "")
		})
	addMatches(&issues, text, irregardlessPattern, "irregardless", "style",
		fixed("Use “regardless” in standard prose."), fixed("regardless"))

	addArticleAgreement(&issues, text)

	addMatches(&issues, text, repeatedPunctuationPattern, "repeated-punctuation", "style",
		fixed("Repeated punctuation can be reduced."),
		func(text string, loc []int) string { return text[loc[0] : loc[0]+1] })

	sortIssues(issues)
	return issues
}

// analyzeTypography runs the typography rules alone, independent of the
// grammar-check toggle: the "Fix typography" command works even when live
// checking is off.
func analyzeTypography(text string) []issue {
	if text == "" {
		return nil
	}
	var issues []issue
	addTypographyIssues(&issues, text)
	sortIssues(issues)
	return issues
}

func sortIssues(issues []issue) {
	sort.SliceStable(issues, func(left, right int) bool {
		if issues[left].from != issues[right].from {
			return issues[left].from < issues[right].from
		}
		return issues[left].to < issues[right].to
	})
}
