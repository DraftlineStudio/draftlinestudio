package plotwalk

import (
	"strings"

	"draftline/internal/dialogue"
	"draftline/internal/plaintext"
	"draftline/internal/types"
)

// Analyze produces the book's fact ledger. Chapters whose text, cast, and
// known places are unchanged reuse their prior facts instead of recomputing.
// It runs after entity resolution (place-kind entities seed the canon) and
// uses the same roster as the dialogue layer, so facts and spans agree.
func Analyze(book *types.BookData, chapters []types.ChapterItem, shouldAnalyze func(types.ChapterItem) bool) *types.PlotwalkData {
	roster := dialogue.ConfirmedRoster(book)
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
		key := CacheKey(text, roster, knownPlaces)
		result.ChapterHashes[index] = key
		if prior != nil && prior.ChapterHashes[index] == key {
			result.Facts = append(result.Facts, priorByChapter[index]...)
			continue
		}
		input := ChapterInput{Text: text, ChapterIndex: index, KnownPlaces: knownPlaces}
		result.Facts = append(result.Facts, ExtractChapter(input, roster)...)
	}
	return result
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
