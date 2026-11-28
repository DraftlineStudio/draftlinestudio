package dialogue

import (
	"strings"

	"draftline/internal/types"
)

// The exported sentence-level surface of this package, consumed by the
// plotwalk fact ledger. It wraps the internals that Analyze folds into
// chapter spans, so attribution logic exists exactly once.

// SentenceResult is one segmented sentence with its attribution reading.
// Offsets are byte offsets into the chapter plaintext, the shared analysis
// coordinate space.
type SentenceResult struct {
	Text  string
	Start int
	End   int
	Block int // paragraph ordinal within the chapter

	// Kind is "narration", "dialogue", or "mixed".
	Kind string

	// Speaker is a roster key, "narrator", or "unknown".
	Speaker string

	// Tier names the attribution evidence: "tag", "adjacent-tag", "pretag",
	// "inferred", "continuation", "ambiguous", or "none".
	Tier       string
	Confidence float64

	// Candidates are the plausible speakers of an ambiguous turn.
	Candidates []string

	// Rule and Evidence record the conversational derivation of an inferred
	// or ambiguous reading.
	Rule     string
	Evidence []string

	// QuotedRanges are the chapter-absolute byte ranges of quoted speech in
	// this sentence, quote marks included.
	QuotedRanges [][2]int

	// QuoteSpan identifies continuous speech and is -1 for narration.
	QuoteSpan int

	// Unquoted is the sentence's text outside quotation, joined.
	Unquoted string
}

// ConfirmedRoster is the book's attribution cast — the same roster the
// dialogue layer itself uses — for callers building on the same attribution.
func ConfirmedRoster(book *types.BookData) []RosterEntry {
	var entries []RosterEntry
	for _, character := range confirmedRoster(book) {
		entries = append(entries, character.entry)
	}
	return entries
}

// InspectionRoster includes indexed people whose character cards are unconfirmed.
func InspectionRoster(book *types.BookData) []RosterEntry {
	roster := confirmedCharacters(book)
	byID := map[string]bool{}
	byName := map[string]bool{}
	for _, member := range roster {
		byID[member.characterID] = true
		byName[member.entry.Key] = true
		for _, alias := range member.entry.Aliases {
			byName[strings.ToLower(strings.TrimSpace(alias))] = true
		}
	}
	if resolved := book.Analysis.EntityResolution; resolved != nil {
		for _, entity := range resolved.Entities {
			name := strings.TrimSpace(entity.Canonical)
			key := strings.ToLower(name)
			if entity.Kind != "person" || key == "" || byName[key] ||
				(entity.CharacterID != "" && byID[entity.CharacterID]) {
				continue
			}
			roster = append(roster, rosterCharacter{entry: RosterEntry{
				Key: key, Name: name, Aliases: entity.Aliases,
			}})
			byName[key] = true
		}
	}
	expandNameParts(roster)
	entries := make([]RosterEntry, 0, len(roster))
	for _, member := range roster {
		entries = append(entries, member.entry)
	}
	return entries
}

// AttributeChapter segments chapter plaintext and attributes every sentence.
func AttributeChapter(text string, roster []RosterEntry) []SentenceResult {
	return AttributeChapterWithScene(text, roster, nil)
}

// AttributeChapterWithScene attributes a chapter with the fact ledger in the
// loop: the explicit-evidence cascade runs first, scene receives that
// preliminary reading and returns per-sentence present roster keys (the
// ledger's narration presence), and conversation-state resolution then runs
// against that single source of scene truth.
func AttributeChapterWithScene(text string, roster []RosterEntry, scene func([]SentenceResult) [][]string) []SentenceResult {
	sentences := chapterSentences(text)
	if len(sentences) == 0 {
		return nil
	}
	chapterCast := ChapterRoster(text, roster)
	attributed, scans, matchers := cascadeSpeakers(sentences, chapterCast)
	var presentAt [][]string
	if scene != nil {
		presentAt = scene(packageResults(sentences, attributed, scans))
	}
	resolveConversation(attributed, sentences, scans, matchers, chapterCast, presentAt)
	return packageResults(sentences, attributed, scans)
}

func packageResults(sentences []sentence, attributed []attributedSentence, scans []quoteScan) []SentenceResult {
	results := make([]SentenceResult, len(sentences))
	for i, sent := range sentences {
		results[i] = SentenceResult{
			Text:         sent.text,
			Start:        sent.start,
			End:          sent.start + len(sent.text),
			Block:        sent.block,
			Kind:         attributed[i].kind,
			Speaker:      attributed[i].speaker,
			Tier:         attributed[i].confidence,
			Confidence:   confidenceByTier[attributed[i].confidence],
			Candidates:   attributed[i].candidates,
			Rule:         attributed[i].rule,
			Evidence:     attributed[i].evidence,
			QuotedRanges: scans[i].quotedRanges,
			QuoteSpan:    scans[i].spanID,
			Unquoted:     scans[i].unquoted,
		}
	}
	return results
}

// Mention is one roster-name occurrence in a stretch of text.
type Mention struct {
	Key   string // roster key
	Start int    // byte offset within the given text
	End   int
}

// MentionFinder locates roster names in text; build it once per roster.
type MentionFinder struct {
	matchers []matcher
}

func NewMentionFinder(roster []RosterEntry) *MentionFinder {
	return &MentionFinder{matchers: buildMatchers(roster)}
}

// LeadingSubjects returns the roster keys forming the text's leading,
// possibly conjoined, subject ("Mara and Quill stepped…") — the sentence's
// actor(s), as opposed to people merely discussed in it.
func (f *MentionFinder) LeadingSubjects(text string) []string {
	return leadingSubjects(text, f.matchers)
}

// Find returns every roster name and alias occurrence in text, in order.
func (f *MentionFinder) Find(text string) []Mention {
	hits := findRosterHits(text, f.matchers)
	mentions := make([]Mention, len(hits))
	for i, hit := range hits {
		mentions[i] = Mention{Key: hit.key, Start: hit.index, End: hit.index + hit.length}
	}
	return mentions
}

// IsSceneSeparator reports whether a sentence is a scene-break marker, the
// same rule attribution resets its scene context on.
func IsSceneSeparator(text string) bool {
	return sceneSeparatorRe.MatchString(text)
}
