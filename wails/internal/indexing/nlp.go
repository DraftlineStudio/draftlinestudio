package indexing

import (
	"crypto/sha256"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/jdkato/prose/v3"
)

// linguisticSpan is prose/v3's local classification of a byte range. The
// model is embedded in the Draftline binary: no manuscript text leaves the
// process and no generative model is involved.
type linguisticSpan struct {
	start int
	end   int
	label string
}

type linguisticEvidence struct {
	spans []linguisticSpan
}

// proseDocumentRuns counts model passes, for the cache's tests.
var proseDocumentRuns atomic.Int64

func analyzeLinguisticEvidence(text string) linguisticEvidence {
	proseDocumentRuns.Add(1)
	// Named-entity extraction requires tokenization and POS tagging, but not
	// sentence segmentation. Models are immutable and shared process-wide by
	// prose, so repeated chapter analysis does not reload them.
	doc, err := prose.NewDocument(text, prose.WithSegmentation(false))
	if err != nil {
		// Deterministic extraction remains a safe fallback if NLP analysis ever
		// rejects malformed input.
		return linguisticEvidence{}
	}

	evidence := linguisticEvidence{spans: make([]linguisticSpan, 0, len(doc.Entities()))}
	for _, entity := range doc.Entities() {
		evidence.spans = append(evidence.spans, linguisticSpan{
			start: entity.Start,
			end:   entity.End(),
			label: strings.ToUpper(entity.Label),
		})
	}
	return evidence
}

type linguisticBatch struct {
	start int
	end   int
	bytes int
}

// linguisticCache keeps each chapter's spans keyed by its exact text, so the
// recurring whole-book analysis pays the model only for chapters that
// changed since the last run. Spans are a few hundred bytes per chapter; the
// cap guards runaway growth across very long sessions, not normal use. A
// chapter analyzed alone can classify a boundary name slightly differently
// than one analyzed inside a batch, the same variance batch sizing already
// has.
var linguisticCache = struct {
	sync.Mutex
	spans map[[sha256.Size]byte][]linguisticSpan
}{spans: map[[sha256.Size]byte][]linguisticSpan{}}

const linguisticCacheLimit = 4096

func analyzeBookLinguisticEvidenceWithOptions(chapters []string, pool AnalysisPoolOptions) []linguisticEvidence {
	result := make([]linguisticEvidence, len(chapters))
	if len(chapters) == 0 {
		return result
	}
	keys := make([][sha256.Size]byte, len(chapters))
	missing := []int{}
	linguisticCache.Lock()
	for index, text := range chapters {
		if text == "" {
			continue
		}
		keys[index] = sha256.Sum256([]byte(text))
		if spans, ok := linguisticCache.spans[keys[index]]; ok {
			result[index] = linguisticEvidence{spans: spans}
		} else {
			missing = append(missing, index)
		}
	}
	linguisticCache.Unlock()
	if len(missing) == 0 {
		return result
	}

	missingTexts := make([]string, len(missing))
	for position, index := range missing {
		missingTexts[position] = chapters[index]
	}
	fresh := analyzeChaptersUncached(missingTexts, pool)

	linguisticCache.Lock()
	if len(linguisticCache.spans)+len(missing) > linguisticCacheLimit {
		linguisticCache.spans = map[[sha256.Size]byte][]linguisticSpan{}
	}
	for position, index := range missing {
		result[index] = fresh[position]
		linguisticCache.spans[keys[index]] = fresh[position].spans
	}
	linguisticCache.Unlock()
	return result
}

func analyzeChaptersUncached(chapters []string, pool AnalysisPoolOptions) []linguisticEvidence {
	result := make([]linguisticEvidence, len(chapters))
	batches := linguisticBatches(chapters, pool)
	pool = normalizeAnalysisPoolOptions(pool, len(batches))
	jobs := make(chan linguisticBatch)
	memory := newAnalysisMemoryGate(pool.MaxInFlightBytes)
	var workers sync.WaitGroup
	for range pool.Workers {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for batch := range jobs {
				weight := memory.acquire(batch.bytes)
				analyzeChapterBatch(chapters, result, batch.start, batch.end)
				memory.release(weight)
			}
		}()
	}
	for _, batch := range batches {
		jobs <- batch
	}
	close(jobs)
	workers.Wait()
	return result
}

func linguisticBatches(chapters []string, pool AnalysisPoolOptions) []linguisticBatch {
	pool = normalizeAnalysisPoolOptions(pool, len(chapters))
	targetCount := pool.Workers
	defaultBatchChapters := (len(chapters) + targetCount - 1) / targetCount
	result := []linguisticBatch{}
	for start := 0; start < len(chapters); {
		end, bytes := start, 0
		for end < len(chapters) {
			nextBytes := len(chapters[end])
			if end > start && ((pool.MaxBatchBytes > 0 && bytes+nextBytes > pool.MaxBatchBytes) || end-start >= defaultBatchChapters) {
				break
			}
			bytes += nextBytes
			end++
			if pool.MaxBatchBytes > 0 && bytes >= pool.MaxBatchBytes {
				break
			}
		}
		result = append(result, linguisticBatch{start: start, end: end, bytes: bytes})
		start = end
	}
	return result
}

func analyzeChapterBatch(chapters []string, result []linguisticEvidence, start, end int) {
	starts := make([]int, end-start)
	var combined strings.Builder
	for index := start; index < end; index++ {
		if index > start {
			combined.WriteString("\n\n")
		}
		starts[index-start] = combined.Len()
		combined.WriteString(chapters[index])
	}

	batchEvidence := analyzeLinguisticEvidence(combined.String())
	localChapter := 0
	for _, span := range batchEvidence.spans {
		for localChapter+1 < len(starts) && span.start >= starts[localChapter]+len(chapters[start+localChapter]) {
			localChapter++
		}
		chapterStart := starts[localChapter]
		chapterEnd := chapterStart + len(chapters[start+localChapter])
		if span.start < chapterStart || span.end > chapterEnd {
			continue
		}
		result[start+localChapter].spans = append(result[start+localChapter].spans, linguisticSpan{
			start: span.start - chapterStart,
			end:   span.end - chapterStart,
			label: span.label,
		})
	}
}

// classification returns the strongest prose label overlapping a candidate.
// PERSON wins over a partially overlapping non-person span because titles and
// common-word trimming can make Draftline's candidate narrower than prose's.
func (e linguisticEvidence) classification(start, end int) (person, nonPerson bool) {
	for _, span := range e.spans {
		if span.end <= start || span.start >= end {
			continue
		}
		if span.label == "PERSON" {
			person = true
		} else {
			nonPerson = true
		}
	}
	if person {
		return true, false
	}
	return false, nonPerson
}
