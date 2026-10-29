import { SetAppDozing } from '../../wailsjs/go/main/App'
import { useDozeStore, type WakeSnapshot } from '../store/dozeStore'
import { useBookStore } from '../store/bookStore'
import { useAppStore } from '../store/appStore'
import { useReadAloudStore } from '../store/readAloudStore'

/** A hidden window (minimized, other workspace) fully dozes: the workspace
 * is torn down and rebuilt from the stores on wake. A window that is visible
 * but unfocused only leans — the Go side frees what it can reload — because
 * reading the manuscript beside another app is a normal way to write. */
export const HIDDEN_DOZE_MS = 5_000
export const BLUR_LEAN_MS = 20_000
const CHECK_MS = 1_000

export type DozeTier = 'awake' | 'lean' | 'doze'

/** Pure tier decision, given how long the window has been away and whether
 * it is hidden right now. Exported for its tests. */
export function dozeTier(now: number, awaySince: number | null, hidden: boolean): DozeTier {
  if (awaySince === null) return 'awake'
  if (hidden) return now - awaySince >= HIDDEN_DOZE_MS ? 'doze' : 'awake'
  return now - awaySince >= BLUR_LEAN_MS ? 'lean' : 'awake'
}

/** Anything that would lose transient state blocks the full doze (leaning is
 * always safe): open dialogs hold unsaved edits, Read Aloud keeps playing in
 * the background, and an opening book must not have its overlay torn down. */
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

let awaySince: number | null = null
let leaning = false

function enterLean(): void {
  if (leaning) return
  leaning = true
  void SetAppDozing(true)
}

function enterDoze(): void {
  leaning = true
  useDozeStore.getState().enterDoze(snapshotPlace())
  void SetAppDozing(true)
}

/** Wakes everything; safe to call at any time, from any signal. */
export function wakeNow(): void {
  awaySince = null
  if (useDozeStore.getState().dozing) useDozeStore.getState().wake()
  if (leaning) {
    leaning = false
    void SetAppDozing(false)
  }
}

/** One poll of the real window state. Focus and blur events are unreliable
 * in the embedded webview, so presence is read, never inferred from events;
 * the listeners below only make waking instant. */
function tick(): void {
  const hidden = document.visibilityState === 'hidden'
  if (!hidden && document.hasFocus()) {
    wakeNow()
    return
  }
  if (!hidden && useDozeStore.getState().dozing) {
    // Visible again (restored, workspace switch back) but not yet focused:
    // the writer can see the window, so rebuild it.
    wakeNow()
    awaySince = Date.now()
    return
  }
  if (awaySince === null) awaySince = Date.now()
  const tier = dozeTier(Date.now(), awaySince, hidden)
  if (tier === 'doze' && !useDozeStore.getState().dozing && !dozeBlocked()) enterDoze()
  else if (tier === 'lean') enterLean()
}

/** Starts the presence poll and the instant-wake listeners. Returns the
 * teardown. */
export function startDozeController(): () => void {
  const timer = setInterval(tick, CHECK_MS)
  const onWakeSignal = () => wakeNow()
  const onVisibility = () => tick()
  window.addEventListener('focus', onWakeSignal)
  window.addEventListener('pointerdown', onWakeSignal)
  window.addEventListener('keydown', onWakeSignal)
  document.addEventListener('visibilitychange', onVisibility)
  return () => {
    clearInterval(timer)
    window.removeEventListener('focus', onWakeSignal)
    window.removeEventListener('pointerdown', onWakeSignal)
    window.removeEventListener('keydown', onWakeSignal)
    document.removeEventListener('visibilitychange', onVisibility)
  }
}
