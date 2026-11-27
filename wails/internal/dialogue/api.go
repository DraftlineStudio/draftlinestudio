package dialogue

import "draftline/internal/types"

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
	// "nearby", "continuation", "alternation", or "none".
	Tier       string
	Confidence float64

	// QuotedRanges are the chapter-absolute byte ranges of quoted speech in
	// this sentence, quote marks included.
	QuotedRanges [][2]int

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

// AttributeChapter segments chapter plaintext and attributes every sentence.
func AttributeChapter(text string, roster []RosterEntry) []SentenceResult {
	sentences := chapterSentences(text)
	if len(sentences) == 0 {
		return nil
	}
	attributed, scans := attributeSpeakers(sentences, ChapterRoster(text, roster))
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
			QuotedRanges: scans[i].quotedRanges,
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
