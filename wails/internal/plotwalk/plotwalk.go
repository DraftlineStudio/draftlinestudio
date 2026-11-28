package plotwalk

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"draftline/internal/dialogue"
	"draftline/internal/types"
)

// Engine identifies this producer; bump the suffix when extraction changes
// so every cached chapter recomputes.
// Engine names the fact producers' behavior version; bump it with ANY
// change to extraction results — cached chapters are reused verbatim while
// it matches, so an unbumped change never reaches analyzed books.
const Engine = "plotwalk-v12"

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
	// recalled[i] marks remembered dialogue — "Ruiz had said" — which keeps
	// its speaker for playback but places nobody in the scene.
	recalled []bool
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
	sents := dialogue.AttributeChapterWithScene(input.Text, roster, func(prelim []dialogue.SentenceResult) [][]string {
		return NarrationPresenceTimeline(prelim, roster)
	})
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
		recalled:  make([]bool, len(sents)),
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
	for i, sent := range sents {
		if sent.Kind == "narration" || len(sent.QuotedRanges) == 0 {
			continue
		}
		switch {
		case recalledTagRe.MatchString(sent.Unquoted):
			ctx.recalled[i] = true
		case sent.Tier == "pretag" && i > 0 && sents[i-1].Kind == "narration" && pluperfectRe.MatchString(sents[i-1].Text):
			ctx.recalled[i] = true
		case sent.Tier == "adjacent-tag" && blockHasRecalledTag(sents, i):
			ctx.recalled[i] = true
		default:
			for j := i - 1; j >= 0; j-- {
				if sents[j].Kind == "narration" {
					continue
				}
				sameParagraph := sents[i].Block == sents[j].Block
				continued := sent.Tier == "continuation" && sents[i].Block-sents[j].Block <= 1
				if sameParagraph || continued {
					ctx.recalled[i] = ctx.recalled[j]
				}
				break
			}
		}
	}
	return ctx
}

// blockHasRecalledTag reports whether any narration sentence in the same
// paragraph carries a remembered tag ("Marsh had said that twice"), which
// makes an adjacent-tag quote remembered speech.
func blockHasRecalledTag(sents []dialogue.SentenceResult, i int) bool {
	for j := range sents {
		if sents[j].Block == sents[i].Block && sents[j].Kind == "narration" && recalledTagRe.MatchString(sents[j].Text) {
			return true
		}
	}
	return false
}

// recalledTagRe spots a pluperfect or conditional dialogue tag ("had said",
// "would say"): the quote is remembered, not spoken in the scene.
var recalledTagRe = regexp.MustCompile(`(?i)\b(?:had|would)\s+(?:just\s+)?(?:said|says|asked|told|replied|answered|whispered|muttered|shouted|called|added|warned|promised)\b`)

// pluperfectRe marks a pretag anchor whose opening clause is set in
// remembered time ("Ruiz had just shrugged."), not one that merely contains
// a subordinate pluperfect ("the way he had been trained").
var pluperfectRe = regexp.MustCompile(`^\W*\p{Lu}[\w'’]*(?:\s+\p{Lu}[\w'’]*)?\s+(?:had|would)\b`)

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
