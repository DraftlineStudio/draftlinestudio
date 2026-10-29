import { SetAppDozing } from '../../wailsjs/go/main/App'
import { useDozeStore, type WakeSnapshot } from '../store/dozeStore'
import { useBookStore } from '../store/bookStore'
import { useAppStore } from '../store/appStore'
import { useReadAloudStore } from '../store/readAloudStore'

/** A hidden window (minimized, other workspace) dozes quickly; a merely
 * unfocused one waits longer, since side-by-side reference reading is a
 * normal way to write. */
export const HIDDEN_DOZE_MS = 5_000
export const BLUR_DOZE_MS = 20_000
const CHECK_MS = 1_000

/** Pure doze decision, given when the window lost focus and visibility
 * (null while it has them). Exported for its tests. */
export function shouldDoze(now: number, blurredAt: number | null, hiddenAt: number | null): boolean {
  if (hiddenAt !== null && now - hiddenAt >= HIDDEN_DOZE_MS) return true
  return blurredAt !== null && now - blurredAt >= BLUR_DOZE_MS
}

/** Anything that would lose transient state or interrupt the writer blocks
 * dozing: open dialogs hold unsaved edits, Read Aloud is audible in the
 * background, and an opening book must not have its overlay torn down. */
export function dozeBlocked(): boolean {
  const book = useBookStore.getState()
  if (book.isOpening) return true
  const dialogs = book.dialogs
  if (dialogs.showNewBookWizard || dialogs.showUnsavedWarning || dialogs.bookLockWarning ||
    dialogs.takeoverRequest || dialogs.handoverReport) return true
  const app = useAppStore.getState()
  if (app.showSettings || app.showMetadata || app.showNewChapter ||
    app.showExportWizard || app.showChapterHistory) return true
  return useReadAloudStore.getState().status !== 'idle'
}

function snapshotPlace(): WakeSnapshot | null {
  const book = useBookStore.getState()
  const editor = book.editorRef
  if (!editor) return null
  return {
    section: book.currentSection,
    index: book.currentIndex,
    selection: editor.state.selection.from,
  }
}

let blurredAt: number | null = null
let hiddenAt: number | null = null
let timer: ReturnType<typeof setInterval> | null = null

function stopTimer(): void {
  if (timer) clearInterval(timer)
  timer = null
}

function enterDoze(): void {
  stopTimer()
  useDozeStore.getState().enterDoze(snapshotPlace())
  void SetAppDozing(true)
}

/** Wakes immediately, from a focus event or a click on the resting screen. */
export function wakeNow(): void {
  blurredAt = null
  hiddenAt = null
  stopTimer()
  if (!useDozeStore.getState().dozing) return
  useDozeStore.getState().wake()
  void SetAppDozing(false)
}

function tick(): void {
  if (useDozeStore.getState().dozing) return
  if (!shouldDoze(Date.now(), blurredAt, hiddenAt) || dozeBlocked()) return
  enterDoze()
}

function away(): void {
  if (!timer) timer = setInterval(tick, CHECK_MS)
}

/** Wires the focus listeners that drive dozing. Returns the teardown. */
export function startDozeController(): () => void {
  const onBlur = () => {
    if (blurredAt === null) blurredAt = Date.now()
    away()
  }
  const onFocus = () => wakeNow()
  const onVisibility = () => {
    if (document.visibilityState === 'hidden') {
      if (hiddenAt === null) hiddenAt = Date.now()
      away()
    } else {
      // Visible again but possibly still unfocused: wake, and let a lasting
      // blur start its own longer countdown.
      wakeNow()
      if (!document.hasFocus()) onBlur()
    }
  }

  window.addEventListener('blur', onBlur)
  window.addEventListener('focus', onFocus)
  document.addEventListener('visibilitychange', onVisibility)
  return () => {
    window.removeEventListener('blur', onBlur)
    window.removeEventListener('focus', onFocus)
    document.removeEventListener('visibilitychange', onVisibility)
    stopTimer()
  }
}
