package plotwalk

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"draftline/internal/dialogue"
	"draftline/internal/types"
)

// Engine identifies this producer; bump the suffix when extraction changes
// so every cached chapter recomputes.
const Engine = "plotwalk-v1"

// ChapterInput locates a chapter in the book. The diagnostic CLI leaves
// everything but Text zero. KnownPlaces are proper place names proven
// outside this chapter (the book-level canon) that the location pass may
// resolve references against.
// Narrator is the display name of the character telling a first-person
// chapter, assigned by the writer; empty when unassigned or third person.
type ChapterInput struct {
	Text         string
	ChapterIndex int
	Section      string
	SectionIndex int
	KnownPlaces  []string
	Narrator     string
}

// chapterContext is everything the producers share for one chapter.
type chapterContext struct {
	input  ChapterInput
	hash   string
	roster []dialogue.RosterEntry
	nameOf map[string]string // roster key → display name
	sents  []dialogue.SentenceResult
	// mentions[i] are roster hits in sentence i, offsets sentence-relative.
	mentions [][]dialogue.Mention
	scene    []int // scene ordinal per sentence
	// speakerOf[i] is the roster key a dialogue sentence resolved to, set by
	// the speech producer for the producers that bind facts to speakers.
	speakerOf map[int]string
	tierOf    map[int]string
	// ner and tokensBySent hold prose/v3 entity spans and POS-tagged tokens,
	// computed together on first use (ner.go).
	ner          []nerSpan
	tokensBySent [][]taggedToken
	nerReady     bool
}

// ExtractChapter runs every fact producer over one chapter and returns the
// ledger facts in source order.
func ExtractChapter(input ChapterInput, roster []dialogue.RosterEntry) []types.Fact {
	ctx := newChapterContext(input, roster)
	if ctx == nil {
		return nil
	}
	var facts []types.Fact
	facts = append(facts, sceneFacts(ctx)...)
	facts = append(facts, speechFacts(ctx)...)
	facts = append(facts, presenceFacts(ctx)...)
	facts = append(facts, locationFacts(ctx)...)
	facts = append(facts, nameFacts(ctx)...)
	facts = append(facts, timeFacts(ctx)...)
	facts = append(facts, attributeFacts(ctx)...)
	facts = append(facts, dialectFacts(ctx)...)
	facts = append(facts, knowledgeFacts(ctx)...)
	facts = append(facts, povFacts(ctx)...)
	sort.SliceStable(facts, func(i, j int) bool {
		if facts[i].StartOffset != facts[j].StartOffset {
			return facts[i].StartOffset < facts[j].StartOffset
		}
		return facts[i].Type < facts[j].Type
	})
	return facts
}

func newChapterContext(input ChapterInput, roster []dialogue.RosterEntry) *chapterContext {
	if strings.TrimSpace(input.Text) == "" {
		return nil
	}
	sents := dialogue.AttributeChapter(input.Text, roster)
	if len(sents) == 0 {
		return nil
	}
	ctx := &chapterContext{
		input:     input,
		hash:      textHash(input.Text),
		roster:    roster,
		nameOf:    map[string]string{},
		sents:     sents,
		mentions:  make([][]dialogue.Mention, len(sents)),
		scene:     make([]int, len(sents)),
		speakerOf: map[int]string{},
		tierOf:    map[int]string{},
	}
	for _, entry := range roster {
		ctx.nameOf[entry.Key] = entry.Name
	}
	finder := dialogue.NewMentionFinder(roster)
	scene := 0
	for i, sent := range sents {
		if dialogue.IsSceneSeparator(sent.Text) {
			scene++
			ctx.scene[i] = scene
			continue
		}
		ctx.scene[i] = scene
		ctx.mentions[i] = finder.Find(sent.Text)
	}
	return ctx
}

// fact builds one ledger fact anchored to sentence sentIdx; start and end
// are chapter-absolute byte offsets.
func (c *chapterContext) fact(factType string, sentIdx, start, end int, subjects []string, object, qualifier, producer string, confidence float64) types.Fact {
	names := make([]string, 0, len(subjects))
	for _, key := range subjects {
		if name := c.nameOf[key]; name != "" {
			names = append(names, name)
		} else {
			names = append(names, key)
		}
	}
	subject := ""
	if len(subjects) > 0 {
		subject = subjects[0]
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%s\x00%d\x00%d\x00%s", c.hash, factType, start, end, subject)))
	return types.Fact{
		ID:             hex.EncodeToString(sum[:])[:16],
		Type:           factType,
		ChapterIndex:   c.input.ChapterIndex,
		Section:        c.input.Section,
		SectionIndex:   c.input.SectionIndex,
		ParagraphIndex: c.sents[sentIdx].Block,
		SentenceIndex:  sentIdx,
		StartOffset:    start,
		EndOffset:      end,
		SubjectNames:   names,
		Object:         object,
		Qualifier:      qualifier,
		Confidence:     confidence,
		Producer:       producer,
	}
}

// quoted reports whether a sentence-relative span sits inside quoted speech.
func (c *chapterContext) quoted(sentIdx, start, end int) bool {
	sent := c.sents[sentIdx]
	for _, r := range sent.QuotedRanges {
		if sent.Start+start >= r[0] && sent.Start+end <= r[1] {
			return true
		}
	}
	return false
}

// CacheKey is the per-chapter cache key: text plus everything extraction
// depends on, the same pattern as the dialogue and style layers.
func CacheKey(text string, roster []dialogue.RosterEntry, knownPlaces []string, narrator string) string {
	hasher := sha256.New()
	fmt.Fprintf(hasher, "%s\x00", Engine)
	for _, entry := range roster {
		fmt.Fprintf(hasher, "%s\x00%s\x00%s\x1f", entry.Key, entry.Name, strings.Join(entry.Aliases, "\x01"))
	}
	fmt.Fprintf(hasher, "\x00%s\x00%s\x00%s", strings.Join(knownPlaces, "\x01"), narrator, text)
	return hex.EncodeToString(hasher.Sum(nil))
}

func textHash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}
