// Package dialogue locates quoted speech in each chapter and attributes it
// to the book's confirmed characters, producing the persisted dialogue layer
// (types.DialogueData) that style inspections, character voice features, and
// Read Aloud casting consume.
package dialogue

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"draftline/internal/plaintext"
	"draftline/internal/types"
)

// Engine identifies this producer; bump the suffix when the algorithm
// changes so every cached chapter recomputes.
// Engine names the attributor's behavior version; bump it with ANY change
// to attribution results — cached chapters are reused verbatim while it
// matches, so an unbumped change never reaches analyzed books.
const Engine = "attribution-v11"

var confidenceByTier = map[string]float64{
	"tag":          0.95,
	"adjacent-tag": 0.90,
	"pretag":       0.75,
	"nearby":       0.60,
	"continuation": 0.55,
	"inferred":     0.80,
	"trail":        0.80,
	"alternation":  0.40,
	"ambiguous":    0.30,
	"none":         0,
}

// Stronger tiers first, for picking a span's attribution from its sentences.
var tierRank = map[string]int{
	"tag": 6, "adjacent-tag": 5, "pretag": 4, "nearby": 3,
	"continuation": 2, "alternation": 1, "none": 0,
}

type rosterCharacter struct {
	entry       RosterEntry
	characterID string
	entityID    string
	name        string
}

// confirmedRoster builds the attributable cast: manual characters plus
// auto-detected ones the writer accepted, the same confirmation rule the
// continuity and search layers use.
func confirmedRoster(book *types.BookData) []rosterCharacter {
	roster := confirmedCharacters(book)
	expandNameParts(roster)
	return roster
}

func confirmedCharacters(book *types.BookData) []rosterCharacter {
	entityByCharacter := map[string]string{}
	if book.Analysis.EntityResolution != nil {
		for _, entity := range book.Analysis.EntityResolution.Entities {
			if entity.CharacterID != "" {
				entityByCharacter[entity.CharacterID] = entity.ID
			}
		}
	}
	var roster []rosterCharacter
	for _, character := range book.StoryBible.Characters {
		if character.IsAutoDetected && character.DetectionStatus != "accepted" {
			continue
		}
		name := strings.TrimSpace(character.Name)
		if name == "" {
			continue
		}
		aliases := append([]string{}, character.SpellingAliases...)
		aliases = append(aliases, character.Aliases...)
		roster = append(roster, rosterCharacter{
			entry: RosterEntry{
				Key:     strings.ToLower(name),
				Name:    name,
				Aliases: aliases,
			},
			characterID: character.ID,
			entityID:    entityByCharacter[character.ID],
			name:        name,
		})
	}
	return roster
}

// nonIdentifyingParts mirrors the Read Aloud twin's list (cast.ts): honorifics
// and connectives never identify a character on their own.
var nonIdentifyingParts = map[string]bool{
	"mr": true, "mrs": true, "ms": true, "miss": true, "dr": true, "sir": true,
	"lady": true, "lord": true, "madam": true, "dame": true, "detective": true,
	"officer": true, "sergeant": true, "captain": true, "lieutenant": true,
	"colonel": true, "general": true, "major": true, "agent": true,
	"professor": true, "doctor": true, "judge": true, "father": true,
	"mother": true, "sister": true, "brother": true, "aunt": true,
	"uncle": true, "the": true, "old": true, "young": true, "saint": true,
	"st": true, "van": true, "von": true, "del": true, "de": true, "la": true,
	"le": true,
}

var namePartSplitRe = regexp.MustCompile(`[\s-]+`)

// nameParts returns the individually identifying capitalized words of a name
// ("Renee Alvarez" → Renee, Alvarez), the Read Aloud twin's rule: dialogue
// beats usually use just the surname or given name, and entity resolution
// does not always record each part as an alias.
func nameParts(alias string) []string {
	var parts []string
	for _, part := range namePartSplitRe.Split(alias, -1) {
		part = strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || r == '\'' || r == '’' {
				return r
			}
			return -1
		}, part)
		runes := []rune(part)
		if len(runes) < 3 || !unicode.IsUpper(runes[0]) || nonIdentifyingParts[strings.ToLower(part)] {
			continue
		}
		parts = append(parts, part)
	}
	return parts
}

// expandNameParts adds derived name parts as aliases; a part claimed by more
// than one character ("Webb" of Marcus Webb and Sarah Webb) identifies nobody
// and is added for no one. A character's explicit names always stand.
func expandNameParts(roster []rosterCharacter) {
	claims := map[string]int{}
	derived := make([][]string, len(roster))
	for i, member := range roster {
		have := map[string]bool{strings.ToLower(member.entry.Name): true}
		for _, alias := range member.entry.Aliases {
			have[strings.ToLower(strings.TrimSpace(alias))] = true
		}
		seen := map[string]bool{}
		for _, source := range append([]string{member.entry.Name}, member.entry.Aliases...) {
			for _, part := range nameParts(source) {
				key := strings.ToLower(part)
				if have[key] || seen[key] {
					continue
				}
				seen[key] = true
				derived[i] = append(derived[i], part)
			}
		}
		for key := range seen {
			claims[key]++
		}
		for key := range have {
			claims[key]++
		}
	}
	for i := range roster {
		for _, part := range derived[i] {
			if claims[strings.ToLower(part)] <= 1 {
				roster[i].entry.Aliases = append(roster[i].entry.Aliases, part)
			}
		}
	}
}

// ChapterRoster narrows the cast to one chapter the way the Read Aloud twin
// does (cast.ts buildRoster): only characters named in the chapter can speak
// here, and an alias is ambiguous only among those present — two Vargas
// elsewhere in the novel must not disable surname tags in a chapter that
// holds just one.
func ChapterRoster(text string, roster []RosterEntry) []RosterEntry {
	// Presence rides on the canonical name or a globally unique alias — an
	// ambiguous surname must not pull every same-named character from the
	// whole novel into this chapter.
	global := map[string]int{}
	for _, entry := range roster {
		seen := map[string]bool{}
		for _, alias := range append([]string{entry.Name}, entry.Aliases...) {
			key := strings.ToLower(strings.TrimSpace(alias))
			if key != "" && !seen[key] {
				seen[key] = true
				global[key]++
			}
		}
	}
	var present []RosterEntry
	for _, entry := range roster {
		if strings.Contains(text, entry.Name) {
			present = append(present, entry)
			continue
		}
		for _, alias := range entry.Aliases {
			if alias != "" && global[strings.ToLower(strings.TrimSpace(alias))] == 1 && strings.Contains(text, alias) {
				present = append(present, entry)
				break
			}
		}
	}
	claims := map[string]int{}
	for _, entry := range present {
		seen := map[string]bool{}
		for _, alias := range append([]string{entry.Name}, entry.Aliases...) {
			key := strings.ToLower(strings.TrimSpace(alias))
			if key != "" && !seen[key] {
				seen[key] = true
				claims[key]++
			}
		}
	}
	narrowed := make([]RosterEntry, 0, len(present))
	for _, entry := range present {
		kept := entry
		kept.Aliases = nil
		for _, alias := range entry.Aliases {
			if alias == entry.Name || claims[strings.ToLower(strings.TrimSpace(alias))] <= 1 {
				kept.Aliases = append(kept.Aliases, alias)
			}
		}
		narrowed = append(narrowed, kept)
	}
	return narrowed
}

// chapterCast applies ChapterRoster narrowing while keeping each member's
// character and entity identifiers.
func chapterCast(text string, roster []rosterCharacter) []rosterCharacter {
	entries := make([]RosterEntry, len(roster))
	byKey := map[string]rosterCharacter{}
	for i, member := range roster {
		entries[i] = member.entry
		byKey[member.entry.Key] = member
	}
	narrowed := ChapterRoster(text, entries)
	cast := make([]rosterCharacter, 0, len(narrowed))
	for _, entry := range narrowed {
		member := byKey[entry.Key]
		member.entry = entry
		cast = append(cast, member)
	}
	return cast
}

// rosterFingerprint folds everything attribution depends on besides the
// text, so a cast change recomputes cached chapters.
func rosterFingerprint(roster []rosterCharacter) string {
	hasher := sha256.New()
	for _, member := range roster {
		fmt.Fprintf(hasher, "%s\x00%s\x00%s\x00%s\x00%s\x1f",
			member.entry.Key, member.name, strings.Join(member.entry.Aliases, "\x01"),
			member.characterID, member.entityID)
	}
	return hex.EncodeToString(hasher.Sum(nil))
}

func chapterCacheKey(text, fingerprint string) string {
	hasher := sha256.New()
	fmt.Fprintf(hasher, "%s\x00%s\x00%s", Engine, fingerprint, text)
	return hex.EncodeToString(hasher.Sum(nil))
}

// chapterSentences splits chapter plaintext into block-tagged sentences.
// Paragraphs are the blank-line blocks StripHTML emits; offsets are byte
// offsets into the chapter plaintext, the shared analysis coordinate space.
func chapterSentences(text string) []sentence {
	var sentences []sentence
	offset := 0
	block := 0
	for _, paragraph := range strings.Split(text, "\n\n") {
		for _, span := range segmentText(paragraph) {
			sentences = append(sentences, sentence{
				text:  paragraph[span.start:span.end],
				start: offset + span.start,
				block: block,
			})
		}
		offset += len(paragraph) + len("\n\n")
		block++
	}
	return sentences
}

// analyzeChapter runs attribution over one chapter and folds the sentence
// results into quote spans plus the chapter's dialogue word counts.
func analyzeChapter(chapterIndex int, text, chapterHash string, roster []rosterCharacter) ([]types.DialogueSpan, types.DialogueChapterStats) {
	stats := types.DialogueChapterStats{ChapterIndex: chapterIndex, TotalWords: len(strings.Fields(text))}
	sentences := chapterSentences(text)
	if len(sentences) == 0 {
		return nil, stats
	}
	entries := make([]RosterEntry, len(roster))
	byKey := make(map[string]rosterCharacter, len(roster))
	for i, member := range roster {
		entries[i] = member.entry
		byKey[member.entry.Key] = member
	}

	attributed, scans := attributeSpeakers(sentences, entries)

	speakerWords := map[string]int{}
	var speakerOrder []string
	for i, scan := range scans {
		words := 0
		for _, quoted := range scan.quotedRanges {
			words += len(strings.Fields(text[quoted[0]:quoted[1]]))
		}
		if words == 0 {
			continue
		}
		stats.DialogueWords += words
		result := attributed[i]
		if result.speaker == speakerUnknown || result.speaker == speakerNarrator {
			continue
		}
		if _, seen := speakerWords[result.speaker]; !seen {
			speakerOrder = append(speakerOrder, result.speaker)
		}
		speakerWords[result.speaker] += words
	}
	for _, key := range speakerOrder {
		stats.SpeakerWords = append(stats.SpeakerWords, types.SpeakerWords{Name: byKey[key].name, Words: speakerWords[key]})
	}

	type aggregate struct {
		start, end  int
		mixed       bool
		speaker     string
		attribution string
	}
	bySpan := map[int]*aggregate{}
	var order []int
	for i, scan := range scans {
		if scan.spanID < 0 || len(scan.quotedRanges) == 0 {
			continue
		}
		agg := bySpan[scan.spanID]
		if agg == nil {
			agg = &aggregate{start: scan.quotedRanges[0][0], end: scan.quotedRanges[0][1], attribution: "none"}
			bySpan[scan.spanID] = agg
			order = append(order, scan.spanID)
		}
		for _, r := range scan.quotedRanges {
			if r[0] < agg.start {
				agg.start = r[0]
			}
			if r[1] > agg.end {
				agg.end = r[1]
			}
		}
		if scan.kind == "mixed" {
			agg.mixed = true
		}
		result := attributed[i]
		if result.speaker != speakerUnknown && result.speaker != speakerNarrator &&
			(agg.speaker == "" || tierRank[result.confidence] > tierRank[agg.attribution]) {
			agg.speaker = result.speaker
			agg.attribution = result.confidence
		}
	}

	sort.Ints(order)
	spans := make([]types.DialogueSpan, 0, len(order))
	for _, id := range order {
		agg := bySpan[id]
		span := types.DialogueSpan{
			ChapterIndex: chapterIndex,
			StartOffset:  agg.start,
			EndOffset:    agg.end,
			Kind:         "dialogue",
			Attribution:  "none",
		}
		if agg.mixed {
			span.Kind = "mixed"
		}
		if agg.speaker != "" {
			member := byKey[agg.speaker]
			span.SpeakerName = member.name
			span.SpeakerEntityID = member.entityID
			span.Attribution = agg.attribution
			span.Confidence = confidenceByTier[agg.attribution]
		}
		idHasher := sha256.New()
		fmt.Fprintf(idHasher, "%s\x00%d\x00%d", chapterHash, agg.start, agg.end)
		span.ID = hex.EncodeToString(idHasher.Sum(nil))[:16]
		spans = append(spans, span)
	}
	return spans, stats
}

// Analyze produces the book's dialogue layer. Chapters whose text and cast
// are unchanged reuse their previous spans instead of recomputing.
func Analyze(book *types.BookData, chapters []types.ChapterItem, shouldAnalyze func(types.ChapterItem) bool) *types.DialogueData {
	roster := confirmedRoster(book)
	fingerprint := rosterFingerprint(roster)

	var prior *types.DialogueData
	if book.Analysis.Dialogue != nil && book.Analysis.Dialogue.Engine == Engine {
		prior = book.Analysis.Dialogue
	}
	priorByChapter := map[int][]types.DialogueSpan{}
	priorStats := map[int]types.DialogueChapterStats{}
	if prior != nil {
		for _, span := range prior.Spans {
			priorByChapter[span.ChapterIndex] = append(priorByChapter[span.ChapterIndex], span)
		}
		for _, stats := range prior.ChapterStats {
			priorStats[stats.ChapterIndex] = stats
		}
	}

	result := &types.DialogueData{
		ChapterHashes: map[int]string{},
		Engine:        Engine,
		Version:       1,
	}
	for index, chapter := range chapters {
		if shouldAnalyze != nil && !shouldAnalyze(chapter) {
			continue
		}
		text := plaintext.StripHTMLForAnalysis(chapter.Content)
		if strings.TrimSpace(text) == "" {
			continue
		}
		key := chapterCacheKey(text, fingerprint)
		result.ChapterHashes[index] = key
		if prior != nil && prior.ChapterHashes[index] == key {
			if stats, ok := priorStats[index]; ok {
				result.Spans = append(result.Spans, priorByChapter[index]...)
				result.ChapterStats = append(result.ChapterStats, stats)
				continue
			}
		}
		spans, stats := analyzeChapter(index, text, key, chapterCast(text, roster))
		result.Spans = append(result.Spans, spans...)
		result.ChapterStats = append(result.ChapterStats, stats)
	}
	return result
}
