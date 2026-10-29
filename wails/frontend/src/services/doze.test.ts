import { describe, it, expect, vi, beforeEach } from 'vitest'

vi.mock('../../wailsjs/go/main/App', () => ({
  SetAppDozing: vi.fn(() => Promise.resolve()),
  IsWindowMinimised: vi.fn(() => Promise.resolve(false)),
}))
vi.mock('../store/readAloudStore', () => ({
  useReadAloudStore: {
    getState: () => ({ status: readAloudStatus }),
  },
}))

let readAloudStatus = 'idle'

import { dozeTier, dozeBlocked, HIDDEN_DOZE_MS, BLUR_LEAN_MS } from './doze'
import { useDozeStore } from '../store/dozeStore'
import { useBookStore } from '../store/bookStore'
import { useAppStore } from '../store/appStore'

describe('dozeTier', () => {
  it('fully dozes a hidden window after its short delay', () => {
    expect(dozeTier(HIDDEN_DOZE_MS, 0, true)).toBe('doze')
    expect(dozeTier(HIDDEN_DOZE_MS - 1, 0, true)).toBe('awake')
  })

  it('only leans a visible unfocused window, after the longer delay', () => {
    expect(dozeTier(BLUR_LEAN_MS, 0, false)).toBe('lean')
    expect(dozeTier(BLUR_LEAN_MS - 1, 0, false)).toBe('awake')
    expect(dozeTier(HIDDEN_DOZE_MS, 0, false)).toBe('awake')
  })

  it('stays awake while present', () => {
    expect(dozeTier(Number.MAX_SAFE_INTEGER, null, false)).toBe('awake')
    expect(dozeTier(Number.MAX_SAFE_INTEGER, null, true)).toBe('awake')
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
