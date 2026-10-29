package main

import (
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"draftline/internal/types"
)

// LintBlocks checks the submitted editor blocks against the grammar and
// typography rules and returns issues with UTF-16 offsets into each block's
// text exactly as it was sent.
func (a *App) LintBlocks(req types.LintRequest) types.LintResponse {
	return a.lint.LintBlocks(req)
}

// configureLint pushes the current settings into the lint engine and tells
// open editors to re-lint when the configuration actually changed.
func (a *App) configureLint(settings types.AppSettings) {
	epoch, changed := a.lint.Configure(settings)
	if changed && a.ctx != nil {
		runtime.EventsEmit(a.ctx, "lint:invalidated", epoch)
	}
}
