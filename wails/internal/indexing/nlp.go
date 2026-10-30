package indexing

import (
	"sync"

	"draftline/internal/lingua"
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

// analyzeLinguisticEvidence reads the chapter's entity spans from the shared
// lingua parse; the parse itself runs once per distinct chapter text
// process-wide, whoever asks first.
func analyzeLinguisticEvidence(text string) linguisticEvidence {
	parsed := lingua.Chapter(text)
	evidence := linguisticEvidence{spans: make([]linguisticSpan, 0, len(parsed.Spans))}
	for _, span := range parsed.Spans {
		evidence.spans = append(evidence.spans, linguisticSpan{start: span.Start, end: span.End, label: span.Label})
	}
	return evidence
}

// analyzeBookLinguisticEvidenceWithOptions parses the book's chapters in
// parallel. Each chapter is parsed alone — never batched with its neighbors —
// so the result is deterministic whatever the worker count, and the fact
// ledger built on the same parse stays stable across machines.
func analyzeBookLinguisticEvidenceWithOptions(chapters []string, pool AnalysisPoolOptions) []linguisticEvidence {
	result := make([]linguisticEvidence, len(chapters))
	if len(chapters) == 0 {
		return result
	}
	pool = normalizeAnalysisPoolOptions(pool, len(chapters))
	jobs := make(chan int)
	memory := newAnalysisMemoryGate(pool.MaxInFlightBytes)
	var workers sync.WaitGroup
	for range pool.Workers {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for index := range jobs {
				weight := memory.acquire(len(chapters[index]))
				result[index] = analyzeLinguisticEvidence(chapters[index])
				memory.release(weight)
			}
		}()
	}
	for index, text := range chapters {
		if text == "" {
			continue
		}
		jobs <- index
	}
	close(jobs)
	workers.Wait()
	return result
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
