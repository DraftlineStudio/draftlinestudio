package main

import "runtime/debug"

// SetAppDozing is the window-focus signal from the frontend. Dozing drops the
// reloadable allocations (the spelling dictionary) and returns every freed
// page to the OS, so a backgrounded Draftline idles as small as it can; waking
// reloads them in the background.
func (a *App) SetAppDozing(dozing bool) {
	a.lint.SetDozing(dozing)
	if dozing {
		go debug.FreeOSMemory()
	}
}
