import { describe, it, expect, vi, beforeEach } from 'vitest'

vi.mock('../../wailsjs/go/main/App', () => ({
  SetAppDozing: vi.fn(() => Promise.resolve()),
}))
vi.mock('../store/readAloudStore', () => ({
  useReadAloudStore: {
    getState: () => ({ status: readAloudStatus }),
  },
}))

let readAloudStatus = 'idle'

import { shouldDoze, dozeBlocked, HIDDEN_DOZE_MS, BLUR_DOZE_MS } from './doze'
import { useDozeStore } from '../store/dozeStore'
import { useBookStore } from '../store/bookStore'
import { useAppStore } from '../store/appStore'

describe('shouldDoze', () => {
  it('dozes a hidden window after its short delay', () => {
    expect(shouldDoze(HIDDEN_DOZE_MS, null, 0)).toBe(true)
    expect(shouldDoze(HIDDEN_DOZE_MS - 1, null, 0)).toBe(false)
  })

  it('dozes a merely unfocused window only after the longer delay', () => {
    expect(shouldDoze(BLUR_DOZE_MS, 0, null)).toBe(true)
    expect(shouldDoze(BLUR_DOZE_MS - 1, 0, null)).toBe(false)
    expect(shouldDoze(HIDDEN_DOZE_MS, 0, null)).toBe(false)
  })

  it('never dozes while focused and visible', () => {
    expect(shouldDoze(Number.MAX_SAFE_INTEGER, null, null)).toBe(false)
  })
})

describe('dozeBlocked', () => {
  beforeEach(() => {
    readAloudStatus = 'idle'
    useAppStore.setState({
      showSettings: false, showMetadata: false, showNewChapter: false,
      showExportWizard: false, showChapterHistory: false,
    })
    useBookStore.setState({
      isOpening: false,
      dialogs: {
        ...useBookStore.getState().dialogs,
        showNewBookWizard: false, showUnsavedWarning: false,
        bookLockWarning: null, takeoverRequest: null, handoverReport: null,
      },
    })
  })

  it('is clear in the resting state', () => {
    expect(dozeBlocked()).toBe(false)
  })

  it('blocks while a dialog holds transient state', () => {
    useAppStore.setState({ showSettings: true })
    expect(dozeBlocked()).toBe(true)
  })

  it('blocks while a book is opening', () => {
    useBookStore.setState({ isOpening: true })
    expect(dozeBlocked()).toBe(true)
  })

  it('blocks while Read Aloud is audible', () => {
    readAloudStatus = 'playing'
    expect(dozeBlocked()).toBe(true)
  })
})

describe('dozeStore', () => {
  it('keeps the wake snapshot through the doze cycle until consumed', () => {
    const snapshot = { section: 'body' as const, index: 2, selection: 41 }
    useDozeStore.getState().enterDoze(snapshot)
    expect(useDozeStore.getState().dozing).toBe(true)
    useDozeStore.getState().wake()
    expect(useDozeStore.getState().dozing).toBe(false)
    expect(useDozeStore.getState().wakeSnapshot).toEqual(snapshot)
    useDozeStore.getState().clearWakeSnapshot()
    expect(useDozeStore.getState().wakeSnapshot).toBeNull()
  })
})
