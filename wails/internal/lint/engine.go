package lint

import (
	"fmt"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"

	"draftline/internal/speller"
	"draftline/internal/types"
)

// Engine holds the lint configuration and serves LintBlocks calls
// concurrently; reads vastly outnumber configuration changes. The spelling
// dictionary is lazy and freeable: it loads in the background while spell
// checking is enabled and is dropped the moment it is turned off.
type Engine struct {
	mu             sync.RWMutex
	grammarEnabled bool
	styleEnabled   bool
	spellEnabled   bool
	language       string
	customWords    map[string]struct{}
	projectWords   map[string]struct{}
	projectNames   []string // display-cased codex roots, offered as suggestions
	bundledWords   map[string]struct{}
	dict           *speller.Dictionary
	loading        bool
	loadGen        int
	dozing         bool

	epoch  atomic.Int64
	notify func(epoch int64)

	suggestMu    sync.Mutex
	suggestCache map[string][]string
}

func NewEngine() *Engine {
	return &Engine{
		grammarEnabled: true,
		styleEnabled:   true,
		spellEnabled:   true,
		customWords:    map[string]struct{}{},
		projectWords:   map[string]struct{}{},
		bundledWords:   map[string]struct{}{},
		suggestCache:   map[string][]string{},
	}
}

// SetNotify registers the callback that tells open editors to re-lint. It
// fires on every change to what the engine would flag: a settings change, a
// project-word change, or the dictionary finishing its load.
func (e *Engine) SetNotify(notify func(epoch int64)) {
	e.notify = notify
}

func (e *Engine) Epoch() int64 {
	return e.epoch.Load()
}

// bump advances the epoch and tells clients their cached results are stale.
func (e *Engine) bump() {
	epoch := e.epoch.Add(1)
	e.suggestMu.Lock()
	e.suggestCache = map[string][]string{}
	e.suggestMu.Unlock()
	if e.notify != nil {
		e.notify(epoch)
	}
}

// Configure applies the writer's settings. Any change to what would be
// flagged bumps the epoch and notifies; the dictionary loads or is freed as
// the spell toggle and language dictate.
func (e *Engine) Configure(settings types.AppSettings) {
	custom := map[string]struct{}{}
	for _, root := range speller.NormalizeWordList(settings.CustomDictionary, false) {
		custom[strings.ToLower(root)] = struct{}{}
	}

	e.mu.Lock()
	changed := e.grammarEnabled != settings.GrammarCheckEnabled ||
		e.styleEnabled != settings.StyleCheckEnabled ||
		e.spellEnabled != settings.SpellCheckEnabled ||
		e.language != settings.SpellLanguage ||
		!sameWordSet(e.customWords, custom)
	languageChanged := e.language != settings.SpellLanguage
	e.grammarEnabled = settings.GrammarCheckEnabled
	e.styleEnabled = settings.StyleCheckEnabled
	e.spellEnabled = settings.SpellCheckEnabled
	e.language = settings.SpellLanguage
	e.customWords = custom
	freed := false
	if !e.spellEnabled {
		// Freed, not idled: the expanded word set is the largest allocation
		// this engine owns, and off means off.
		freed = e.dict != nil
		e.dict = nil
		e.loading = false
		e.loadGen++
	} else if !e.dozing && (e.dict == nil && !e.loading || languageChanged) {
		e.startLoadLocked()
	}
	e.mu.Unlock()
	if freed {
		go debug.FreeOSMemory()
	}

	if changed {
		e.bump()
	}
}

// SetProjectWords replaces the transient project words: confirmed character
// names and aliases, which should pass the spell check but never enter the
// writer's personal dictionary.
func (e *Engine) SetProjectWords(names []string) {
	roots := speller.NormalizeWordList(names, true)
	words := make(map[string]struct{}, len(roots))
	for _, root := range roots {
		words[strings.ToLower(root)] = struct{}{}
	}
	e.mu.Lock()
	changed := !sameWordSet(e.projectWords, words)
	e.projectWords = words
	e.projectNames = roots
	e.mu.Unlock()
	if changed {
		e.bump()
	}
}

// SetDozing puts the engine into its background idle: the dictionary — its
// largest allocation — is dropped while the window sits unfocused, and
// reloaded the moment the writer comes back. The reload's completion bumps
// the epoch, so the rebuilt editor re-lints with spelling once it is ready.
func (e *Engine) SetDozing(dozing bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.dozing == dozing {
		return
	}
	e.dozing = dozing
	if dozing {
		e.dict = nil
		e.loading = false
		e.loadGen++
		return
	}
	if e.spellEnabled && e.dict == nil && !e.loading {
		e.startLoadLocked()
	}
}

func sameWordSet(left, right map[string]struct{}) bool {
	if len(left) != len(right) {
		return false
	}
	for word := range left {
		if _, ok := right[word]; !ok {
			return false
		}
	}
	return true
}

// startLoadLocked begins a background dictionary load; the generation counter
// cancels a stale load when the language changes or spell checking turns off
// mid-flight. Callers hold e.mu.
func (e *Engine) startLoadLocked() {
	if e.dict != nil && !e.loading {
		e.dict = nil
	}
	e.loadGen++
	generation := e.loadGen
	e.loading = true
	language := e.language
	go func() {
		// Expansion churns through far more heap than the dictionary keeps;
		// hand that slack back to the OS instead of letting it sit as RSS.
		defer debug.FreeOSMemory()
		dict, err := speller.Load(language)
		bundled := speller.LoadSupplement()
		e.mu.Lock()
		if generation != e.loadGen {
			e.mu.Unlock()
			return
		}
		e.loading = false
		if err != nil {
			e.mu.Unlock()
			return
		}
		e.dict = dict
		e.bundledWords = bundled
		e.mu.Unlock()
		e.bump()
	}()
}

func (e *Engine) wordConfigLocked() *speller.WordConfig {
	// The maps are replaced wholesale on every change, never mutated, so
	// sharing them outside the lock is safe.
	return &speller.WordConfig{
		Custom:  e.customWords,
		Ignored: e.projectWords,
		Bundled: e.bundledWords,
	}
}

// LintBlocks lints each submitted block and returns issues with UTF-16
// offsets into the block text as it was sent.
func (e *Engine) LintBlocks(req types.LintRequest) types.LintResponse {
	// The epoch is read before the config: a bump that lands mid-request then
	// makes this response look stale, and the client re-lints. Read after, the
	// response could carry results from the old config under the new epoch,
	// and the client would cache them as current.
	epoch := e.epoch.Load()
	e.mu.RLock()
	grammar, style, spell := e.grammarEnabled, e.styleEnabled, e.spellEnabled
	dict := e.dict
	cfg := e.wordConfigLocked()
	e.mu.RUnlock()

	results := make([]types.LintBlockResult, 0, len(req.Blocks))
	for _, block := range req.Blocks {
		var issues []issue
		if req.Mode == "typography" {
			issues = analyzeTypography(block.Text)
		} else {
			if grammar || style {
				issues = filterByKind(analyzeGrammar(block.Text), grammar, style)
			}
			if spell && dict != nil {
				issues = append(issues, spellingIssues(block.Text, dict, cfg)...)
				sortIssues(issues)
			}
		}
		results = append(results, blockResult(block, issues))
	}
	return types.LintResponse{
		Epoch:      epoch,
		SpellReady: dict != nil,
		Results:    results,
	}
}

// SpellSuggest returns did-you-mean candidates for a flagged word, the
// immediate high-confidence fixes merged with the indexed search.
func (e *Engine) SpellSuggest(word string, limit int) []string {
	if limit <= 0 {
		limit = 5
	}
	e.mu.RLock()
	dict := e.dict
	cfg := e.wordConfigLocked()
	names := e.projectNames
	e.mu.RUnlock()
	if dict == nil {
		return []string{}
	}

	key := fmt.Sprintf("%s|%d", strings.ToLower(speller.CleanWord(word)), limit)
	e.suggestMu.Lock()
	if cached, ok := e.suggestCache[key]; ok {
		e.suggestMu.Unlock()
		return cached
	}
	e.suggestMu.Unlock()

	// Codex names rank ahead of dictionary words: a near-miss of an invented
	// name is far likelier to mean the name than any real word near it.
	suggestions := speller.NearWords(word, names, limit)
	seen := make(map[string]struct{}, len(suggestions))
	for _, suggestion := range suggestions {
		seen[strings.ToLower(suggestion)] = struct{}{}
	}
	for _, suggestion := range dict.Suggest(word, cfg, limit) {
		if len(suggestions) >= limit {
			break
		}
		if _, dup := seen[strings.ToLower(suggestion)]; dup {
			continue
		}
		seen[strings.ToLower(suggestion)] = struct{}{}
		suggestions = append(suggestions, suggestion)
	}
	if suggestions == nil {
		suggestions = []string{}
	}

	e.suggestMu.Lock()
	if len(e.suggestCache) >= 256 {
		e.suggestCache = map[string][]string{}
	}
	e.suggestCache[key] = suggestions
	e.suggestMu.Unlock()
	return suggestions
}

func spellingIssues(text string, dict *speller.Dictionary, cfg *speller.WordConfig) []issue {
	var issues []issue
	for _, loc := range speller.WordPattern.FindAllStringIndex(text, -1) {
		// Words glued to digits (mp3, 4x4 fragments) stay unflagged.
		if prev, ok := runeBefore(text, loc[0]); ok && prev >= '0' && prev <= '9' {
			continue
		}
		if next, ok := runeAt(text, loc[1]); ok && next >= '0' && next <= '9' {
			continue
		}
		word := text[loc[0]:loc[1]]
		if dict.CheckWord(word, cfg) {
			continue
		}
		issues = append(issues, issue{
			rule: "spelling", kind: "spelling",
			from: loc[0], to: loc[1],
			message:      fmt.Sprintf("“%s” is not in the dictionary.", word),
			replacements: []string{},
		})
	}
	return issues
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
