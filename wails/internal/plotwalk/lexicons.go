package plotwalk

import (
	"regexp"
	"strings"
	"unicode"

	"draftline/internal/entityresolution"
)

// isHonorificWord reports whether a lowercase token is a title or its
// abbreviation.
func isHonorificWord(lower string) bool {
	trimmed := strings.TrimSuffix(lower, ".")
	return entityresolution.DefaultHonorifics[trimmed] || entityresolution.IsHonorificAbbrev(trimmed)
}

// Cue lexicons, seeded from internal/indexing/evidence.go and
// internal/continuity but owned here: evidence stays frozen for backward
// compatibility while these evolve with the ledger.

var (
	transitionCueRe = regexp.MustCompile(`(?i)\b(arriv(?:ed|es|ing)|enter(?:ed|s|ing)?|return(?:ed|s|ing)?|stepp?(?:ed|s|ing)\s+(?:in|into|inside|through)|walk(?:ed|s|ing)\s+(?:in|into|inside|through)|burst\s+(?:in|into|through)|came\s+(?:in|into|inside|through)|join(?:ed|s|ing))\b`)

	// "left" alone is too ambiguous (left hand, turned left); it only reads
	// as an exit with a departure object.
	exitCueRe = regexp.MustCompile(`(?i)\b(depart(?:ed|s|ing)?|exit(?:ed|s|ing)?|escap(?:ed|es|ing)|fled|storm(?:ed|s|ing)\s+(?:out|off)|walk(?:ed|s|ing)\s+(?:out|away|off)|slipp?(?:ed|ing)\s+(?:out|away)|left\s+(?:(?:the\s+)?` + placeNouns + `|for|them|him|her|without))\b`)

	clockRe   = regexp.MustCompile(`\b(\d{1,2}):(\d{2})(?:\s*([ap])\.?\s*m\.?)?\b`)
	daypartRe = regexp.MustCompile(`(?i)\b(morning|afternoon|evening|night|midnight|noon|dawn|dusk|sunrise|sunset|tonight|today|tomorrow|yesterday)\b`)

	relativeTimeRe = regexp.MustCompile(`(?i)\b((?:a|an|one|two|three|four|five|six|seven|eight|nine|ten|several|few|\d+)\s+(?:minutes?|hours?|days?|weeks?|months?|years?)\s+(?:later|earlier|ago|before|after(?:ward|wards)?)|(?:later|earlier)\s+that\s+(?:morning|afternoon|evening|night|day)|the\s+(?:next|previous|following)\s+(?:morning|afternoon|evening|night|day|week|month|year))\b`)

	ageRe            = regexp.MustCompile(`(?i)\b(\d{1,3})[- ]year[- ]old\b`)
	firstPersonAgeRe = regexp.MustCompile(`(?i)\bI\s*(['’]m|\s+am|\s+was)\s+(\d{1,3})\b`)
	ageUnitAfterRe   = regexp.MustCompile(`(?i)^\s*(minutes?|hours?|days?|weeks?|months?|miles?|feet|meters?|percent|pounds?|kilos?|dollars?|blocks?|steps?)\b`)

	colorRe      = regexp.MustCompile(`(?i)\b(amber|auburn|black|blond|blonde|blue|brown|chestnut|gray|grey|green|hazel|red|silver|white|violet)\b`)
	handednessRe = regexp.MustCompile(`(?i)\b(left|right)[- ]handed\b`)

	injuryCueRe = regexp.MustCompile(`(?i)\b(shot|stabbed|struck|wounded|grazed|slashed|pierced|gashed|bruised|broken?|fractured|sprained|burned|burnt|bitten|torn|dislocated|shattered)\b`)
	bodyPartRe  = regexp.MustCompile(`(?i)\b((?:left|right)\s+)?(shoulder|arm|leg|hand|knee|chest|head|face|rib|ribs|thigh|ankle|wrist|back|hip|foot|eye|neck|stomach|gut|jaw|temple|cheek|elbow|forearm|calf|shin|side)\b`)

	// placeNouns is the curated head-noun list a location phrase must end in;
	// prepositions alone would flag "in the dark" and "at a loss".
	placeNouns = `(?:room|house|home|kitchen|office|hall|hallway|cell|station|yard|garden|barn|workshop|shop|store|church|chapel|school|hospital|bar|tavern|inn|pub|club|nightclub|dancehall|roadhouse|speakeasy|steakhouse|pizzeria|teahouse|winery|distillery|taproom|alehouse|bistro|grill|brewery|bakery|saloon|lounge|casino|arcade|theater|theatre|cinema|museum|gallery|gym|salon|clinic|pharmacy|bookshop|bookstore|motel|hotel|apartment|flat|cabin|cottage|shack|warehouse|basement|attic|garage|porch|deck|alley|street|road|bridge|dock|pier|harbor|beach|shore|forest|woods|field|meadow|clearing|cave|camp|tent|car|truck|van|train|bus|plane|boat|ship|library|courtroom|precinct|morgue|lab|laboratory|diner|cafe|restaurant|market|plaza|square|park|cemetery|graveyard|mill|mine|tower|castle|palace|courtyard|stairwell|elevator|lobby|corridor|bedroom|bathroom|parlor|study|cellar|kiln|foundry|stable|orchard|vineyard|farmhouse|lighthouse|bunker|hangar|depot|wharf|quay|rooftop|roof|balcony|terrace|den|pantry|foyer|vestibule|crypt|vault|tunnel|sewer|quarry|ridge|valley|canyon|gorge|riverbank|creek|pond|lake|marsh|swamp|moor|heath|plain|desert|dune|glacier|summit|peak|trailhead|crossroads|intersection|driveway|sidewalk|platform|concourse|terminal|gate|checkpoint|outpost|garrison|fort|fortress|keep|dungeon|throne\s+room|interrogation\s+room|waiting\s+room|engine\s+room|boiler\s+room)`

	// placePredicationRe: a sentence that opens with a capitalized phrase
	// doing something a building does ("O'Callaghan's sat just off the
	// corner"). properLocation's filters decide whether the phrase is a
	// place; the trailing locative preposition is required in code.
	placePredicationRe = regexp.MustCompile(`^\s*(\p{Lu}[\pL'’-]*(?:\s+\p{Lu}[\pL'’-]*){0,3})\s+(?:sat|stood|occupied|loomed|sprawled|nestled|squatted|rose|hunched)\b`)

	locativePrepRe = regexp.MustCompile(`(?i)\b(?:in|on|at|off|across|between|beside|near|over|behind|along|above|below)\b`)

	// placeClauseRe: a locative preposition whose clause reaches a concrete
	// place word. "stood at the end of a narrow granite lane" passes;
	// "sat heavily in his memory" does not.
	placeClauseRe = regexp.MustCompile(`(?i)\b(?:in|on|at|off|across|between|beside|near|over|behind|along|above|below|beneath|beyond)\b[^.!?;]*?\b(?:` + placeNouns[3:len(placeNouns)-1] + `|building|corner|block|lot|lane|boulevard|row|strip|district|quarter|waterfront|crossing|promenade|grounds|premises)\b`)

	// locationRe: a preposition, an article or possessive pronoun, up to two
	// modifiers, ending in a place noun.
	locationRe = regexp.MustCompile(`(?i)\b(?:in|into|inside|at|near|outside|behind|beneath|beyond|under|across|through|toward|towards|between|beside|along|past|opposite)\s+(?:the|a|an|his|her|their|its)\s+((?:[\pL-]+\s+){0,2}?` + placeNouns + `)\b`)

	// motionToPlaceRe: the lexicon rule's shape behind a motion verb's "to"
	// ("went to the station").
	motionToPlaceRe = regexp.MustCompile(`(?i)\b(?:` + motionVerbs + `)(?:\s+(?:back|over|down|up|straight|out))?\s+to\s+(?:the|a|an|his|her|their|its)\s+((?:[\pL-]+\s+){0,2}?` + placeNouns + `)\b`)

	// possessivePlaceRe matches the place phrase after a roster possessive:
	// the "'s workshop" in "Quill's workshop" or "'s Coat Store".
	possessivePlaceRe = regexp.MustCompile(`(?i)^['’]s\s+((?:[\pL-]+\s+){0,2}?` + placeNouns + `)\b`)

	// possessiveTailPlaceRe matches a place phrase governed by a possessive
	// that already carries its apostrophe: the " back room" after
	// "O'Callaghan's".
	possessiveTailPlaceRe = regexp.MustCompile(`(?i)^\s+((?:[\pL-]+\s+){0,2}?` + placeNouns + `)\b`)

	// properPlaceRe: a preposition followed by a run of capitalized tokens —
	// a named place the place-noun lexicon cannot know ("at Vinnie's",
	// "into The Rusty Anchor"). Precision comes from the filters in
	// properLocation, not the pattern.
	properPlaceRe = regexp.MustCompile(`\b(?:in|into|inside|at|near|outside|behind|beyond|toward|towards|between|beside|along|past|opposite)\s+(?:the\s+)?(\p{Lu}[\pL'’-]*(?:\s+\p{Lu}[\pL'’-]*){0,3})`)

	// coordPlaceRe continues a proven place across a coordination: the
	// "and El Brinco" after "between JoKo's".
	coordPlaceRe = regexp.MustCompile(`^(?:\s*,)?\s+and\s+(?:the\s+)?(\p{Lu}[\pL'’-]*(?:\s+\p{Lu}[\pL'’-]*){0,3})`)

	// compoundTailRe extends a lexicon place noun that is really a modifier
	// ("a bar district" is a district, not a bar).
	compoundTailRe = regexp.MustCompile(`^\s+(?i:district|quarter|strip|row|complex|grounds|lot|floor|level|wing|annex|crawl|scene)\b`)

	// predicationStateRe: a state adjective right after a predication verb is
	// something buildings do ("sat dark", "stood empty").
	predicationStateRe = regexp.MustCompile(`(?i)^\s*(?:dark|empty|silent|quiet|shuttered|closed|unlit|dim|abandoned|deserted|squat|low)\b`)

	// locativePronounRe: a spatial preposition aimed at a pronoun ("beside
	// it", "across from them") anchors a predication spatially.
	locativePronounRe = regexp.MustCompile(`(?i)\b(?:beside|behind|above|below|beneath|opposite|across\s+from|next\s+to)\s+(?:it|them)\b`)

	// motionToRe: bare "to" names a place only after a motion verb ("walked
	// to RocBar"); speech and transfer take people ("talked to Mara").
	motionToRe = regexp.MustCompile(`\b(?i:` + motionVerbs + `)(?:\s+(?i:back|over|down|up|straight|out))?\s+(?i:to)\s+(?:(?i:the)\s+)?(\p{Lu}[\pL'’-]*(?:\s+\p{Lu}[\pL'’-]*){0,3})`)

	// ofPlaceRe: a structural noun bound to a proper place by "of" ("the
	// corner of Dearborn").
	ofPlaceRe = regexp.MustCompile(`\b(?i:corner|corners|edge|end|side|stretch|block|intersection|middle|heart|foot|top|outskirts|mouth)\s+(?i:of)\s+(?:(?i:the)\s+)?(\p{Lu}[\pL'’-]*(?:\s+\p{Lu}[\pL'’-]*){0,3})`)
)

// motionVerbs move a body somewhere; transfer verbs like sent or brought are
// excluded because their "to" takes a recipient as often as a place.
const motionVerbs = `walk(?:ed|s|ing)?|went|go(?:es|ing|ne)?|ran|run(?:s|ning)?|drove|driv(?:es|ing|en)|rode|rid(?:es|ing)|head(?:ed|s|ing)?|cross(?:ed|es|ing)?|hurried|hurr(?:ies|ying)|stroll(?:ed|s|ing)?|wander(?:ed|s|ing)?|march(?:ed|es|ing)?|return(?:ed|s|ing)?|mov(?:ed|es|ing)|came|com(?:es|ing)|climb(?:ed|s|ing)?|rac(?:ed|es|ing)|rush(?:ed|es|ing)?|follow(?:ed|s|ing)?|led|lead(?:s|ing)?|fled|flee(?:s|ing)?|slipp(?:ed|ing)|slips?|sprint(?:ed|s|ing)?|jogg(?:ed|ing)|jogs?`

// properPlaceStop are capitalized words that follow a preposition without
// being places: calendar terms, deities, languages.
var properPlaceStop = map[string]bool{
	"january": true, "february": true, "march": true, "april": true, "may": true, "june": true,
	"july": true, "august": true, "september": true, "october": true, "november": true, "december": true,
	"monday": true, "tuesday": true, "wednesday": true, "thursday": true, "friday": true, "saturday": true, "sunday": true,
	"christmas": true, "easter": true, "thanksgiving": true, "halloween": true, "hanukkah": true, "ramadan": true,
	"god": true, "lord": true, "jesus": true, "heaven": true,
	"english": true, "french": true, "spanish": true, "german": true, "italian": true,
	"russian": true, "chinese": true, "japanese": true, "latin": true, "greek": true,
}

var (
	knowledgeLearnRe = regexp.MustCompile(`(?i)\b(?:learn(?:ed|t|s|ing)?|discover(?:ed|s|ing)?|found\s+out|realiz(?:ed|es|ing)|notic(?:ed|es|ing)|recogniz(?:ed|es|ing)|became\s+aware)\b`)
	knowledgeKnowRe  = regexp.MustCompile(`(?i)\b(?:knows?|knew|underst(?:ood|ands?)|remembers?|remembered|believes?|believed|suspects?|suspected|is\s+aware|was\s+aware|were\s+aware)\b`)
	knowledgeShareRe = regexp.MustCompile(`(?i)\b(?:tells?|told|informs?|informed|warns?|warned|explains?|explained|reveals?|revealed|shares?|shared|admits?|admitted|confess(?:es|ed)?|withholds?|withheld)\b`)
	negationBeforeRe = regexp.MustCompile(`(?i)\b(?:didn['’]t|did\s+not|doesn['’]t|does\s+not|don['’]t|do\s+not|couldn['’]t|could\s+not|can['’]t|cannot|never|not)\s*$`)
)

// predicationClause reports whether the clause after a predication verb
// anchors it spatially: a locative reaching a concrete place noun, a state
// adjective, or a spatial preposition aimed at a pronoun. "sat heavily in
// his memory" passes none of them.
func predicationClause(clause string) bool {
	return placeClauseRe.MatchString(clause) || predicationStateRe.MatchString(clause) || locativePronounRe.MatchString(clause)
}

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
