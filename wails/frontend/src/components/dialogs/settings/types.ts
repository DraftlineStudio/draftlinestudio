// Settings Dialog Types

import type { types } from '../../../../wailsjs/go/models'
import type { AIProviderMode, AITaskRoutes } from '../../../services/aiRouting'
import type { SpellLanguage } from '../../../services/dictionaryWords'

export type SettingsSection = 'author' | 'application' | 'plugins' | 'ai' | 'readaloud' | 'about' | 'plugin'

export type AIMode = AIProviderMode
export type AIProvider = 'claude' | 'openai' | ''
export type ThemeMode = 'light' | 'dark' | 'auto'
export type ColorblindMode = '' | 'protan' | 'deutan' | 'tritan'
export type EditorFontSize = 'small' | 'normal' | 'large'
export type UIScale = 'compact' | 'normal' | 'large' | 'larger'
export type AnalysisCPUProfile = 'adaptive' | 'gentle' | 'balanced' | 'fast'

export type ClaudeCodeSetupStep = 'idle' | 'running' | 'auth' | 'auth-waiting' | 'done' | 'error'
export type TestStatus = 'idle' | 'testing' | 'ok' | 'error'

export interface AuthorSectionProps {
  author: string
  setAuthor: (v: string) => void
  publisher: string
  setPublisher: (v: string) => void
}

export interface ApplicationSectionProps {
  saveDir: string
  setSaveDir: (v: string) => void
  themeMode: ThemeMode
  setThemeMode: (v: ThemeMode) => void
  colorblindMode: ColorblindMode
  setColorblindMode: (v: ColorblindMode) => void
  highContrast: boolean
  setHighContrast: (v: boolean) => void
  autoThemeUseManual: boolean
  setAutoThemeUseManual: (v: boolean) => void
  autoThemeDawn: string
  setAutoThemeDawn: (v: string) => void
  autoThemeDusk: string
  setAutoThemeDusk: (v: string) => void
  activityAutoSaveEnabled: boolean
  setActivityAutoSaveEnabled: (v: boolean) => void
  spellLanguage: SpellLanguage
  setSpellLanguage: (v: SpellLanguage) => void
  analysisCPUProfile: AnalysisCPUProfile
  setAnalysisCPUProfile: (v: AnalysisCPUProfile) => void
  bookFont: string
  setBookFont: (v: string) => void
  editorFontSize: EditorFontSize
  setEditorFontSize: (v: EditorFontSize) => void
  uiScale: UIScale
  setUIScale: (v: UIScale) => void
  onBrowse: () => void
}

export interface AIStudioSectionProps {
  aiEnabled: boolean
  setAiEnabled: (v: boolean) => void
  aiMode: AIMode
  setAiMode: (v: AIMode) => void
  taskRoutes: AITaskRoutes
  setTaskRoutes: (v: AITaskRoutes) => void
  provider: AIProvider
  setProvider: (v: AIProvider) => void
  apiKey: string
  setApiKey: (v: string) => void
  hasStoredKey: boolean
  onClearKey: () => void
  debugLogging: boolean
  setDebugLogging: (v: boolean) => void
  model: string
  setModel: (v: string) => void
  providers: types.AIProvider[]
  onProvidersChanged: () => void
  proseGuide: string
  setProseGuide: (v: string) => void
  // Claude Code state
  ccStatus: types.ClaudeCodeStatus | null
  ccChecking: boolean
  ccSetupStep: ClaudeCodeSetupStep
  ccSetupLog: string[]
  onCheckCC: () => void
  onSetup: () => void
  onOpenAuth: () => void
  // Codex CLI state (ChatGPT accounts) — same lifecycle as Claude Code
  cxStatus: types.ClaudeCodeStatus | null
  cxChecking: boolean
  cxSetupStep: ClaudeCodeSetupStep
  cxSetupLog: string[]
  onCheckCx: () => void
  onSetupCx: () => void
  onOpenCxAuth: () => void
}

export interface AboutSectionProps {
  appVersion: string
}

export interface ReadAloudSectionProps {
  voice: string
  setVoice: (v: string) => void
  speed: number
  setSpeed: (v: number) => void
  threads: 'single' | 'auto'
  setThreads: (v: 'single' | 'auto') => void
}
