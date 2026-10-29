package lint

import (
	"sync"
	"sync/atomic"

	"draftline/internal/types"
)

// Engine holds the lint configuration and serves LintBlocks calls
// concurrently; reads vastly outnumber configuration changes.
type Engine struct {
	mu             sync.RWMutex
	grammarEnabled bool
	styleEnabled   bool
	epoch          atomic.Int64
}

func NewEngine() *Engine {
	return &Engine{grammarEnabled: true, styleEnabled: true}
}

// Configure applies the writer's settings and reports whether anything the
// client should re-lint for actually changed. A change bumps the epoch, so
// responses produced under the old configuration identify themselves as stale.
func (e *Engine) Configure(settings types.AppSettings) (epoch int64, changed bool) {
	e.mu.Lock()
	changed = e.grammarEnabled != settings.GrammarCheckEnabled ||
		e.styleEnabled != settings.StyleCheckEnabled
	e.grammarEnabled = settings.GrammarCheckEnabled
	e.styleEnabled = settings.StyleCheckEnabled
	e.mu.Unlock()
	if changed {
		return e.epoch.Add(1), true
	}
	return e.epoch.Load(), false
}

func (e *Engine) Epoch() int64 {
	return e.epoch.Load()
}

// LintBlocks lints each submitted block and returns issues with UTF-16
// offsets into the block text as it was sent.
func (e *Engine) LintBlocks(req types.LintRequest) types.LintResponse {
	e.mu.RLock()
	grammar, style := e.grammarEnabled, e.styleEnabled
	e.mu.RUnlock()

	results := make([]types.LintBlockResult, 0, len(req.Blocks))
	for _, block := range req.Blocks {
		var issues []issue
		switch {
		case req.Mode == "typography":
			issues = analyzeTypography(block.Text)
		case grammar || style:
			issues = filterByKind(analyzeGrammar(block.Text), grammar, style)
		}
		results = append(results, blockResult(block, issues))
	}
	return types.LintResponse{Epoch: e.epoch.Load(), Results: results}
}

func filterByKind(issues []issue, grammar, style bool) []issue {
	kept := issues[:0]
	for _, is := range issues {
		if is.kind == "style" {
			if style {
				kept = append(kept, is)
			}
		} else if grammar {
			kept = append(kept, is)
		}
	}
	return kept
}

func blockResult(block types.LintBlock, issues []issue) types.LintBlockResult {
	convertOffsetsToUTF16(block.Text, issues)
	out := make([]types.LintIssue, len(issues))
	for i, is := range issues {
		reps := is.replacements
		if reps == nil {
			reps = []string{}
		}
		out[i] = types.LintIssue{
			Rule: is.rule, Kind: is.kind,
			From: is.from, To: is.to,
			Message: is.message, Replacements: reps,
		}
	}
	return types.LintBlockResult{ID: block.ID, Issues: out}
}
