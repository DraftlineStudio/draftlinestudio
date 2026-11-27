package main

import (
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"draftline/internal/lexicon"
	"draftline/internal/types"
)

// LintBlocks checks the submitted editor blocks against the spelling,
// grammar, and typography rules and returns issues with UTF-16 offsets into
// each block's text exactly as it was sent.
func (a *App) LintBlocks(req types.LintRequest) types.LintResponse {
	return a.lint.LintBlocks(req)
}

// SpellSuggest returns did-you-mean candidates for a flagged word.
func (a *App) SpellSuggest(word string, limit int) []string {
	return a.lint.SpellSuggest(word, limit)
}

// SetLintBookLexicon replaces the transient project words with the book's
// derived lexicon: names that pass the spell check without entering the
// writer's personal dictionary.
func (a *App) SetLintBookLexicon(book types.BookData) {
	a.lint.SetProjectWords(lexicon.BookWords(&book))
}

// initLint wires the engine's re-lint signal to open editors. Any change to
// what the engine would flag reaches them as one event.
func (a *App) initLint() {
	a.lint.SetNotify(func(epoch int64) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "lint:invalidated", epoch)
		}
	})
}

// configureLint pushes the current settings into the lint engine; the engine
// notifies open editors itself when anything writer-visible changed.
func (a *App) configureLint(settings types.AppSettings) {
	a.lint.Configure(settings)
}
