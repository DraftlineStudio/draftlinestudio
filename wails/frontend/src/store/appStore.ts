import { create } from 'zustand'
import { LoadSettings, SaveSettings, BrowseForDirectory, GetRecentProjects, AddRecentProject, RemoveRecentProject, ClearRecentProjects } from '../../wailsjs/go/main/App'
import { types } from '../../wailsjs/go/models'
import type { main } from '../../wailsjs/go/models'
import type { Section } from '../types/draftline'
import type { AITaskRoutes } from '../services/aiRouting'
import type { SpellLanguage } from '../services/dictionaryWords'

type RecentProject = types.RecentProject

export interface AppSettings {
  // Application
  default_author: string
  default_publisher: string
  // Retired. The copyright page is written from the book record on Book &
  // Editions; nothing reads this any more. The field stays so a settings file
  // written before the change still parses, and so a round-trip through the
  // settings screen does not quietly delete what an author typed into it.
  default_copyright: string
  default_save_dir: string
  dark_mode: boolean
  theme_mode: 'light' | 'dark' | 'auto'
  colorblind_mode: '' | 'protan' | 'deutan' | 'tritan'
  high_contrast: boolean
  auto_theme_use_manual: boolean
  auto_theme_dawn: string
  auto_theme_dusk: string
  activity_autosave_enabled: boolean
  custom_dictionary: string[]
  spell_check_enabled: boolean
  grammar_check_enabled: boolean
  style_check_enabled: boolean
  spell_language: SpellLanguage
  cast_enabled: boolean
  story_bible_enabled: boolean
  analysis_enabled: boolean
  analysis_cpu_profile: 'adaptive' | 'gentle' | 'balanced' | 'fast'
  // Read Aloud (opt-in local TTS)
  read_aloud_enabled: boolean
  read_aloud_voice: string
  read_aloud_speed: number
  read_aloud_device: 'native'
  read_aloud_threads: 'single' | 'auto'
  read_aloud_volume: number
  read_aloud_glow: boolean
  // AI
  ai_enabled: boolean
  ai_mode: string
  ai_task_routes: AITaskRoutes
  ai_provider: 'claude' | 'openai' | ''
  characters_lane_view: 'grid' | 'heat' | 'weave'
  has_api_key: boolean
  ai_debug_logging: boolean
  ai_model: string
  ai_providers: types.AIProvider[]
  prose_guide: string
  // Editor display
  book_font: string
  editor_font_size: 'small' | 'normal' | 'large'  // Editor display size: 12/14/16
  ui_scale: 'compact' | 'normal' | 'large' | 'larger'  // Whole-interface size
  scratchpad_font_size: string  // Scratch-note text size in px, '' for default
  // Sidebar
  sidebar_panel_width: number
  sidebar_active_section: string // glyph section id, or '' when closed
  // Updates
  update_check_enabled: boolean
  // Plugin platform: which installed plugins this user has switched on,
  // and each plugin's own settings bag (opaque to the host).
  plugins_enabled: Record<string, boolean>
  plugin_settings: Record<string, Record<string, unknown>>
}

interface AppStore {
  settings: AppSettings
  showSettings: boolean
  loaded: boolean
  recentProjects: RecentProject[]
  showWelcome: boolean

  // App-level UI state (status bar, panels, self-contained dialogs).
  // Dialogs entangled with the save pipeline (unsaved-changes warning,
  // new-book wizard) live in bookStore instead.
  statusMessage: string
  setStatusMessage: (msg: string) => void
  leftPanelOpen: boolean
  toggleLeftPanel: () => void
  showMetadata: boolean
  openMetadataDialog: () => void
  closeMetadataDialog: () => void
  showNewChapter: boolean
  newChapterSection: Section | null
  openNewChapterDialog: (section: Section) => void
  closeNewChapterDialog: () => void
  showExportWizard: boolean
  openExportWizard: (formatID?: string) => void
  /** The edition format the export wizard should open on, if one was chosen. */
  exportFormatID: string | null
  clearExportFormat: () => void
  closeExportWizard: () => void
  showChapterHistory: boolean
  openChapterHistory: () => void
  closeChapterHistory: () => void
  bottomToolOpen: boolean
  /** Which tab the bottom dock should show when it is next opened. */
  bottomToolView: string | null
  bottomToolHeight: number
  openStorySearch: (view?: string) => void
  clearBottomToolView: () => void
  closeBottomTool: () => void
  setBottomToolHeight: (height: number) => void

  loadSettings: () => Promise<void>
  /** Resolves false when the write failed; the failure is also shown to the writer. */
  saveSettings: (patch: Partial<AppSettings>) => Promise<boolean>
  // Optional target lets callers deep-link a specific settings section
  // (e.g. the Read Aloud rail icon when the voice model needs setup).
  openSettings: (section?: string) => void
  closeSettings: () => void
  settingsInitialSection: string | null
  browseForDirectory: () => Promise<string>
  loadRecentProjects: () => Promise<void>
  addRecentProject: (project: RecentProject) => Promise<void>
  removeRecentProject: (path: string) => Promise<void>
  clearRecentProjects: () => Promise<void>
  setShowWelcome: (show: boolean) => void
  // Set by the background update check when a newer release exists. Carries
  // the full check result so the settings dialog can offer the download at
  // once instead of asking for a second check.
  updateAvailable: { label: string; result: main.UpdateCheckResult } | null
  setUpdateAvailable: (update: { label: string; result: main.UpdateCheckResult } | null) => void
}

// saveChain serializes all backend SaveSettings writes so two rapid
// saveSettings calls can never interleave (and drop a setting) on the Go side.
// Each call merges into in-memory state synchronously, then chains the backend
// write; the chained write always snapshots the newest merged state.
let saveChain: Promise<unknown> = Promise.resolve()

const DEFAULT_SETTINGS: AppSettings = {
  default_author: '',
  default_publisher: '',
  default_copyright: '',
  default_save_dir: '',
  dark_mode: true,
  theme_mode: 'dark',
  colorblind_mode: '',
  high_contrast: false,
  auto_theme_use_manual: true,
  auto_theme_dawn: '06:30',
  auto_theme_dusk: '19:00',
  activity_autosave_enabled: true,
  custom_dictionary: [],
  spell_check_enabled: true,
  grammar_check_enabled: true,
  style_check_enabled: true,
  spell_language: 'en_US',
  cast_enabled: true,
  story_bible_enabled: true,
  analysis_enabled: true,
  analysis_cpu_profile: 'adaptive',
  read_aloud_enabled: false,
  read_aloud_voice: 'af_heart',
  read_aloud_speed: 1.1,
  read_aloud_device: 'native',
  read_aloud_threads: 'auto',
  read_aloud_volume: 1,
  read_aloud_glow: true,
  ai_enabled: false,
  ai_mode: 'claudecode',
  ai_task_routes: {},
  ai_provider: '',
  characters_lane_view: 'grid',
  has_api_key: false,
  ai_debug_logging: false,
  ai_model: '',
  ai_providers: [],
  prose_guide: '',
  book_font: 'Merriweather',
  editor_font_size: 'normal',
  ui_scale: 'normal',
  scratchpad_font_size: '',
  sidebar_panel_width: 280,
  sidebar_active_section: 'dashboard',
  update_check_enabled: true,
  plugins_enabled: {},
  plugin_settings: {},
}

export const useAppStore = create<AppStore>((set, get) => ({
  settings: DEFAULT_SETTINGS,
  showSettings: false,
  loaded: false,
  recentProjects: [],
  showWelcome: true,

  statusMessage: 'Ready',
  setStatusMessage: (msg) => set({ statusMessage: msg }),
  updateAvailable: null,
  setUpdateAvailable: (update) => set({ updateAvailable: update }),
  leftPanelOpen: true,
  toggleLeftPanel: () => set(s => ({ leftPanelOpen: !s.leftPanelOpen })),
  showMetadata: false,
  openMetadataDialog: () => set({ showMetadata: true }),
  closeMetadataDialog: () => set({ showMetadata: false }),
  showNewChapter: false,
  newChapterSection: null,
  openNewChapterDialog: (section) => set({ showNewChapter: true, newChapterSection: section }),
  closeNewChapterDialog: () => set({ showNewChapter: false, newChapterSection: null }),
  showExportWizard: false,
  exportFormatID: null,
  openExportWizard: (formatID) => set({ showExportWizard: true, exportFormatID: formatID ?? null }),
  clearExportFormat: () => set({ exportFormatID: null }),
  closeExportWizard: () => set({ showExportWizard: false }),
  showChapterHistory: false,
  openChapterHistory: () => set({ showChapterHistory: true }),
  closeChapterHistory: () => set({ showChapterHistory: false }),
  bottomToolOpen: false,
  bottomToolView: null,
  bottomToolHeight: 280,
  openStorySearch: (view) => set({ bottomToolOpen: true, bottomToolView: view ?? null }),
  clearBottomToolView: () => set({ bottomToolView: null }),
  closeBottomTool: () => set({ bottomToolOpen: false }),
  setBottomToolHeight: (height) => set({ bottomToolHeight: Math.max(170, Math.min(height, 560)) }),

  loadSettings: async () => {
    try {
      const raw = await LoadSettings()
      const settings: AppSettings = {
        ...DEFAULT_SETTINGS,
        ...raw,
        ai_provider: (raw.ai_provider as AppSettings['ai_provider']) ?? '',
        ai_mode: (raw.ai_mode as AppSettings['ai_mode']) || 'claudecode',
        ai_task_routes: (raw as unknown as Partial<AppSettings>).ai_task_routes ?? {},
        theme_mode: (raw.theme_mode as AppSettings['theme_mode']) || (raw.dark_mode ? 'dark' : 'light'),
        colorblind_mode: (['protan', 'deutan', 'tritan'] as const).find(m => m === raw.colorblind_mode) ?? '',
        high_contrast: raw.high_contrast === true,
        editor_font_size: (raw.editor_font_size as AppSettings['editor_font_size']) || 'normal',
        ui_scale: (['compact', 'large', 'larger'] as const).find(s => s === raw.ui_scale) ?? 'normal',
        scratchpad_font_size: typeof raw.scratchpad_font_size === 'string' ? raw.scratchpad_font_size : '',
        characters_lane_view: raw.characters_lane_view === 'heat' || raw.characters_lane_view === 'weave'
          ? raw.characters_lane_view
          : 'grid',
        analysis_cpu_profile: ['adaptive', 'gentle', 'balanced', 'fast'].includes(raw.analysis_cpu_profile)
          ? raw.analysis_cpu_profile as AppSettings['analysis_cpu_profile']
          : 'adaptive',
        custom_dictionary: (raw as unknown as Partial<AppSettings>).custom_dictionary ?? [],
        spell_language: (['en_GB', 'en_CA', 'en_AU'] as const).find(lang => lang === raw.spell_language) ?? 'en_US',
        read_aloud_voice: raw.read_aloud_voice || 'af_heart',
        read_aloud_speed: Math.min(2.0, Math.max(0.8, Number(raw.read_aloud_speed) || 1.1)),
        read_aloud_device: 'native',
        read_aloud_threads: raw.read_aloud_threads === 'single' ? 'single' : 'auto',
        read_aloud_volume: Math.min(1, Math.max(0, Number.isFinite(Number(raw.read_aloud_volume)) ? Number(raw.read_aloud_volume) : 1)),
        plugins_enabled: raw.plugins_enabled ?? {},
        plugin_settings: (raw.plugin_settings as AppSettings['plugin_settings']) ?? {},
      }
      set({ settings, loaded: true })
    } catch {
      set({ loaded: true })
    }
    // The dictionary itself lives in the Go lint engine, which loads it for
    // the configured language at startup and on every settings save.
  },

  saveSettings: (patch) => {
    // Merge into in-memory state synchronously so callers (and later saves)
    // always see the newest settings immediately.
    set({ settings: { ...get().settings, ...patch } })
    // Chain the backend write. Snapshot the latest merged state INSIDE the
    // chained callback so a queued save always persists the newest values,
    // and writes are ordered — no lost update from interleaving.
    const run = saveChain.then(async (): Promise<boolean> => {
      try {
        await SaveSettings(types.AppSettings.createFrom(get().settings))
        return true
      } catch (e) {
        // The screen is already showing the new value, so saying nothing here
        // is how a setting quietly reverts on the next launch. Reported rather
        // than thrown: most callers fire and forget.
        get().setStatusMessage(`Could not save settings: ${e}`)
        return false
      }
    })
    saveChain = run
    return run
  },

  settingsInitialSection: null,
  openSettings: (section) => set({ showSettings: true, settingsInitialSection: section ?? null }),
  closeSettings: () => set({ showSettings: false, settingsInitialSection: null }),

  browseForDirectory: async () => {
    try {
      return await BrowseForDirectory()
    } catch {
      return ''
    }
  },

  loadRecentProjects: async () => {
    try {
      const projects = await GetRecentProjects()
      set({ recentProjects: projects || [] })
    } catch (e) {
      console.error('Failed to load recent projects:', e)
    }
  },

  addRecentProject: async (project: { type: string; path: string; name: string; lastOpened: string; stats: { books?: number; chapters: number; words: number } }) => {
    try {
      // Convert to Wails model
      const wailsProject = types.RecentProject.createFrom(project)
      await AddRecentProject(wailsProject)
      await get().loadRecentProjects()
    } catch (e) {
      console.error('Failed to add recent project:', e)
    }
  },

  removeRecentProject: async (path: string) => {
    try {
      await RemoveRecentProject(path)
      set({ recentProjects: get().recentProjects.filter(p => p.path !== path) })
    } catch (e) {
      console.error('Failed to remove recent project:', e)
    }
  },

  clearRecentProjects: async () => {
    try {
      await ClearRecentProjects()
      set({ recentProjects: [] })
    } catch (e) {
      console.error('Failed to clear recent projects:', e)
    }
  },

  setShowWelcome: (show: boolean) => set({ showWelcome: show }),

}))
