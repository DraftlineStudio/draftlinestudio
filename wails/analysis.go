package main

import (
	"fmt"
	"runtime/debug"

	"draftline/internal/dialogue"
	"draftline/internal/indexing"
	"draftline/internal/plotwalk"
	"draftline/internal/styleinspect"
	"draftline/internal/types"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// AnalyzeBook runs the bundled local analysis pipeline as one coherent job.
// Keeping orchestration here prevents app.go from regaining the analysis
// responsibility removed by its package refactor.
func (a *App) AnalyzeBook(bookData types.BookData) types.FullAnalysisResult {
	budget, done, ok := a.beginAnalysis(bookData)
	if !ok {
		return types.FullAnalysisResult{Success: false, Error: analysisBusyMessage}
	}
	defer done()
	// Analysis churns through far more heap than its result keeps; hand that
	// slack back to the OS instead of letting it sit as resident memory.
	defer func() { go debug.FreeOSMemory() }()

	chapterCount := len(indexing.AllChapters(&bookData))
	a.emitAnalysisProgress(types.StoryAnalysisProgress{
		Phase: "characters", Message: fmt.Sprintf("Analyzing characters across %d chapters", chapterCount),
		Current: 0, Total: chapterCount, Percent: 5,
	})

	// IndexBook invalidates evidence because entity ids may change. Keep the
	// previous cache available to AnalyzeEvidence so unchanged chapters can be
	// reused after entity resolution instead of passing through ProseV3 again.
	priorEvidence := bookData.Analysis.Evidence
	priorEntities := bookData.Analysis.EntityResolution
	pool := indexing.AnalysisPoolOptions{Workers: budget.Workers, MaxInFlightBytes: budget.MaxInFlightBytes, MaxBatchBytes: budget.MaxBatchBytes}
	indexResult := indexing.IndexBookWithOptions(&bookData, pool)
	if !indexResult.Success {
		return types.FullAnalysisResult{Success: false, Error: indexResult.Error}
	}
	bookData = indexResult.Book
	if entityIDsStable(priorEntities, bookData.Analysis.EntityResolution) {
		bookData.Analysis.Evidence = priorEvidence
	}

	a.emitAnalysisProgress(types.StoryAnalysisProgress{
		Phase: "relationships", Message: "Mapping confirmed character relationships",
		Current: 1, Total: 1, Percent: 45,
	})
	analyzer := indexing.NewRelationshipAnalyzer()
	relationships, err := analyzer.AnalyzeBook(bookData)
	if err != nil {
		return types.FullAnalysisResult{Success: false, Error: err.Error()}
	}
	bookData.Analysis.Relationships = relationships
	bookData.Analysis.Evidence = indexing.AnalyzeEvidenceWithOptions(&bookData, a.emitAnalysisProgress, pool)
	a.emitAnalysisProgress(types.StoryAnalysisProgress{
		Phase: "dialogue", Message: "Attributing dialogue to the cast",
		Current: chapterCount, Total: chapterCount, Percent: 84,
	})
	bookData.Analysis.Dialogue = dialogue.Analyze(&bookData, indexing.AllChapters(&bookData), indexing.ShouldAnalyzeChapter)
	a.emitAnalysisProgress(types.StoryAnalysisProgress{
		Phase: "story", Message: "Measuring story pacing",
		Current: chapterCount, Total: chapterCount, Percent: 89,
	})
	// Story metrics run after dialogue so pacing reads the attributed
	// dialogue counts instead of re-scanning quotes.
	bookData.Analysis.Story = indexing.AnalyzeStory(&bookData, a.emitAnalysisProgress)
	a.emitAnalysisProgress(types.StoryAnalysisProgress{
		Phase: "plotwalk", Message: "Building the fact ledger",
		Current: chapterCount, Total: chapterCount, Percent: 94,
	})
	bookData.Analysis.Plotwalk = plotwalk.Analyze(&bookData, indexing.AllChapters(&bookData), indexing.ShouldAnalyzeChapter)
	a.emitAnalysisProgress(types.StoryAnalysisProgress{
		Phase: "style", Message: "Reading for style",
		Current: chapterCount, Total: chapterCount, Percent: 96,
	})
	bookData.Analysis.Style = styleinspect.Analyze(&bookData, indexing.AllChapters(&bookData), indexing.ShouldAnalyzeChapter)
	if bookData.Analysis.Version < 6 {
		bookData.Analysis.Version = 6
	}
	a.emitAnalysisProgress(types.StoryAnalysisProgress{
		Phase: "complete", Message: "Story analysis current", Current: chapterCount, Total: chapterCount, Percent: 100,
	})
	return types.FullAnalysisResult{Success: true, Book: bookData}
}

func entityIDsStable(before, after *types.EntityData) bool {
	if before == nil || after == nil || len(before.Entities) != len(after.Entities) {
		return false
	}
	ids := make(map[string]string, len(before.Entities))
	for _, entity := range before.Entities {
		ids[entity.Canonical] = entity.ID
	}
	for _, entity := range after.Entities {
		if ids[entity.Canonical] != entity.ID {
			return false
		}
	}
	return true
}

func (a *App) emitAnalysisProgress(progress types.StoryAnalysisProgress) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "analysis:progress", progress)
	}
}
