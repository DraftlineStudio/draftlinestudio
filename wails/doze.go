package main

import (
	"log"
	"runtime/debug"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// IsWindowMinimised reports the native window state for the doze controller:
// the webview's own focus and visibility signals are unreliable on Linux, so
// presence is asked of GTK itself.
func (a *App) IsWindowMinimised() bool {
	if a.ctx == nil {
		return false
	}
	return runtime.WindowIsMinimised(a.ctx)
}

// SetAppDozing is the window-focus signal from the frontend. Dozing drops the
// reloadable allocations (the spelling dictionary) and returns every freed
// page to the OS, so a backgrounded Draftline idles as small as it can; waking
// reloads them in the background.
func (a *App) SetAppDozing(dozing bool) {
	if dozing {
		log.Print("doze: freeing reloadable memory")
	} else {
		log.Print("doze: waking, reloading")
	}
	a.lint.SetDozing(dozing)
	if dozing {
		go debug.FreeOSMemory()
	}
}
