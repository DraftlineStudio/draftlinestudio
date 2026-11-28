package plotwalk

import (
	"strings"

	"draftline/internal/dialogue"
	"draftline/internal/plaintext"
	"draftline/internal/types"
)

// ChapterKeys returns the per-chapter cache key Analyze persists in
// ChapterHashes, so consumers of a persisted ledger can detect chapters whose
// text, cast, places, or narrator have changed since the facts were built.
func ChapterKeys(book *types.BookData, chapters []types.ChapterItem) map[int]string {
	roster := dialogue.InspectionRoster(book)
	places := knownPlaces(book)
	keys := map[int]string{}
	for index, chapter := range chapters {
		text := plaintext.StripHTMLForAnalysis(chapter.Content)
		if strings.TrimSpace(text) == "" {
			continue
		}
		keys[index] = CacheKey(text, roster, places, NarratorName(book, chapter.ID))
	}
	return keys
}

// Analyze produces the book's fact ledger. Chapters whose text, cast, and
// known places are unchanged reuse their prior facts instead of recomputing.
// It runs after entity resolution (place-kind entities seed the canon) and
// includes indexed people even before the writer confirms their character cards.
func Analyze(book *types.BookData, chapters []types.ChapterItem, shouldAnalyze func(types.ChapterItem) bool) *types.PlotwalkData {
	roster := dialogue.InspectionRoster(book)
	knownPlaces := knownPlaces(book)

	var prior *types.PlotwalkData
	if book.Analysis.Plotwalk != nil && book.Analysis.Plotwalk.Engine == Engine {
		prior = book.Analysis.Plotwalk
	}
	priorByChapter := map[int][]types.Fact{}
	if prior != nil {
		for _, fact := range prior.Facts {
			priorByChapter[fact.ChapterIndex] = append(priorByChapter[fact.ChapterIndex], fact)
		}
	}

	result := &types.PlotwalkData{
		Engine:        Engine,
		Version:       1,
		ChapterHashes: map[int]string{},
	}
	for index, chapter := range chapters {
		if shouldAnalyze != nil && !shouldAnalyze(chapter) {
			continue
		}
		text := plaintext.StripHTMLForAnalysis(chapter.Content)
		if strings.TrimSpace(text) == "" {
			continue
		}
		narrator := NarratorName(book, chapter.ID)
		key := CacheKey(text, roster, knownPlaces, narrator)
		result.ChapterHashes[index] = key
		if prior != nil && prior.ChapterHashes[index] == key {
			result.Facts = append(result.Facts, priorByChapter[index]...)
			continue
		}
		input := ChapterInput{Text: text, ChapterIndex: index, KnownPlaces: knownPlaces, Narrator: narrator}
		result.Facts = append(result.Facts, ExtractChapter(input, roster)...)
	}
	applyAuthorSpeakers(book, result)
	result.SuggestedNarrator, _ = SuggestNarrator(result.Facts)
	return result
}

// applyAuthorSpeakers upgrades facts the writer has answered: an attributed
// continuity decision names who speaks an ambiguous line, carried at full
// confidence, and lapses with the fact ID when the prose changes.
func applyAuthorSpeakers(book *types.BookData, result *types.PlotwalkData) {
	if book.Analysis.Continuity == nil {
		return
	}
	byFact := map[string]types.ContinuityDecision{}
	for _, decision := range book.Analysis.Continuity.Decisions {
		if decision.Status == "attributed" && decision.FactID != "" && decision.SpeakerName != "" {
			byFact[decision.FactID] = decision
		}
	}
	if len(byFact) == 0 {
		return
	}
	for i := range result.Facts {
		fact := &result.Facts[i]
		decision, ok := byFact[fact.ID]
		if !ok || !strings.HasPrefix(fact.Type, "speech.") {
			continue
		}
		fact.Type = "speech.line"
		fact.SubjectNames = []string{decision.SpeakerName}
		if decision.SpeakerCharacterID != "" {
			fact.SubjectIDs = []string{decision.SpeakerCharacterID}
		}
		fact.Qualifier = "author"
		fact.Producer = "author:decision"
		fact.Confidence = 1
	}
}

// NarratorName resolves the assigned narrator's display name for a chapter:
// the chapter override when one exists, else the book-level assignment.
func NarratorName(book *types.BookData, chapterID string) string {
	id := book.StoryBible.NarratorCharacterID
	if override, ok := book.StoryBible.ChapterNarrators[chapterID]; ok {
		id = override
	}
	if id == "" {
		return ""
	}
	for _, character := range book.StoryBible.Characters {
		if character.ID == id {
			return strings.TrimSpace(character.Name)
		}
	}
	return ""
}

// knownPlaces is the book-level place canon: names and aliases of entities
// the detector classified as places, so a place proven anywhere resolves its
// references in every chapter.
func knownPlaces(book *types.BookData) []string {
	if book.Analysis.EntityResolution == nil {
		return nil
	}
	seen := map[string]bool{}
	var places []string
	add := func(name string) {
		name = strings.Join(strings.Fields(name), " ")
		key := strings.ToLower(name)
		if name == "" || seen[key] {
			return
		}
		seen[key] = true
		places = append(places, name)
	}
	for _, entity := range book.Analysis.EntityResolution.Entities {
		if entity.Kind != "place" {
			continue
		}
		add(entity.Canonical)
		for _, alias := range entity.Aliases {
			add(alias)
		}
	}
	return places
}
