import type { Setting, SettingInput } from '../../bindings/github.com/xuthus5/mssh/internal/model/models'
import { applyUIFont, clampUIFontSize, DEFAULT_UI_FONT_FALLBACK_FAMILY, DEFAULT_UI_FONT_FAMILY, DEFAULT_UI_FONT_SIZE, normalizeUIFontFallbackFamily, normalizeUIFontFamily } from '@/lib/uiFont'
import {
  DEFAULT_TERMINAL_SCROLLBACK_LINES,
  DEFAULT_TERMINAL_RENDERER,
  normalizeAutoCloseTerminalOnExit,
  normalizeAutoReconnect,
  normalizeCopyOnSelect,
  normalizeHistoryPredict,
  normalizeRestoreTabsOnStartup,
  normalizeScrollbackLines,
  normalizeTerminalRenderer,
  normalizeTerminalRightClickAction,
  useTerminalBehaviorStore,
  type TerminalRenderer,
  type TerminalRightClickAction,
} from '@/store/terminalBehaviorStore'
import { useAppStore } from '@/store/appStore'
import {
  DEFAULT_KEYWORD_HIGHLIGHT_SETTINGS,
  normalizeKeywordHighlightSettings,
  useTerminalKeywordHighlightStore,
  type KeywordHighlightSettings,
} from '@/store/terminalKeywordHighlightStore'
import { SettingService, TerminalService } from '@/lib/wails'
import { DEFAULT_KEEP_ALIVE_SECONDS, normalizeKeepAliveSeconds } from '@/hooks/keepAliveSettings'
import { DEFAULT_SHELL_PROTECTION, normalizeShellProtection, SHELL_PROTECTION_SETTING_KEY } from '@/hooks/shellProtectionSettings'
import { LANGUAGE_SETTING_KEY, type AppLanguage, useLanguageStore } from '@/i18n'
import { logger } from '@/lib/logger'
import { Events } from '@wailsio/runtime'
export const generalSettingKeys = [
  'terminal.max_pool_size', 'terminal.default_keep_alive', SHELL_PROTECTION_SETTING_KEY, 'terminal.default_term_type',
  'terminal.right_click_action', 'terminal.copy_on_select', 'terminal.scrollback_lines', 'terminal.auto_reconnect', 'terminal.restore_tabs_on_startup', 'terminal.renderer', 'terminal.history_predict', 'terminal.auto_close_terminal_on_exit', 'terminal.local_shell', 'terminal.local_shell_args', 'terminal.local_shell_cwd', 'terminal.local_shell_login', 'terminal.keyword_highlight', 'appearance.ui_font_family',
  'appearance.ui_font_fallback_family', 'appearance.ui_font_size',
  'application.close_button_action', 'application.log_dir', 'application.log_retention_days',
  'application.debug', 'application.webview_gpu',
  'application.proxy_mode', 'application.proxy_url', 'application.proxy_no_proxy',
  'application.proxy_username', 'application.proxy_password', 'application.proxy_password_saved',
  LANGUAGE_SETTING_KEY,
]

export const DEFAULT_TERMINAL_POOL_SIZE = 10

export const DEFAULT_PROXY_NO_PROXY =
  'localhost,127.0.*,10.0.*,172.16.*,172.17.*,172.18.*,172.19.*,172.20.*,172.21.*,172.22.*,172.23.*,172.24.*,172.25.*,172.26.*,172.27.*,172.28.*,172.29.*,172.30.*,172.31.*,192.168.*,.internal'

export type CloseButtonAction = 'tray' | 'exit'
export type NetworkProxyMode = 'system' | 'direct' | 'manual'
export type WebviewGpu = 'never' | 'always'

export interface GeneralSettings {
  maxPoolSize: number
  defaultKeepAlive: number
  shellProtection: boolean
  defaultTermType: string
  uiFontFamily: string
  uiFontFallbackFamily: string
  uiFontSize: number
  rightClickAction: TerminalRightClickAction
  copyOnSelect: boolean
  scrollbackLines: number
  autoReconnect: boolean
  restoreTabsOnStartup: boolean
  renderer: TerminalRenderer
  historyPredict: boolean
  autoCloseTerminalOnExit: boolean
  localShell: string
  localShellArgs: string
  localShellCwd: string
  localShellLogin: boolean
  keywordHighlightEnabled: boolean
  keywordHighlightCaseInsensitive: boolean
  keywordHighlightRules: KeywordHighlightSettings['rules']
  closeButtonAction: CloseButtonAction
  debug: boolean
  webviewGpu: WebviewGpu
  logDir: string
  logRetentionDays: number
  proxyMode: NetworkProxyMode
  proxyURL: string
  proxyNoProxy: string
  proxyUsername: string
  proxyPassword: string
  proxyPasswordSaved: boolean
  clearProxyPassword: boolean
  language: AppLanguage
}

export interface GeneralPreview { uiFontFamily?: string; uiFontFallbackFamily?: string; uiFontSize?: number }
export interface EventEnvelope<T> { data?: T }

export const defaultGeneralSettings: GeneralSettings = {
  maxPoolSize: DEFAULT_TERMINAL_POOL_SIZE, defaultKeepAlive: DEFAULT_KEEP_ALIVE_SECONDS, shellProtection: DEFAULT_SHELL_PROTECTION, defaultTermType: 'xterm-256color',
  uiFontFamily: DEFAULT_UI_FONT_FAMILY, uiFontFallbackFamily: DEFAULT_UI_FONT_FALLBACK_FAMILY,
  uiFontSize: DEFAULT_UI_FONT_SIZE,
  rightClickAction: 'menu', copyOnSelect: false, scrollbackLines: DEFAULT_TERMINAL_SCROLLBACK_LINES, autoReconnect: false, restoreTabsOnStartup: true, renderer: DEFAULT_TERMINAL_RENDERER, historyPredict: false, autoCloseTerminalOnExit: false, localShell: '', localShellArgs: '', localShellCwd: '', localShellLogin: true,
  keywordHighlightEnabled: DEFAULT_KEYWORD_HIGHLIGHT_SETTINGS.enabled,
  keywordHighlightCaseInsensitive: DEFAULT_KEYWORD_HIGHLIGHT_SETTINGS.caseInsensitive,
  keywordHighlightRules: DEFAULT_KEYWORD_HIGHLIGHT_SETTINGS.rules,
  closeButtonAction: 'tray',
  debug: false, webviewGpu: 'never',
  logDir: '',
  logRetentionDays: 30,
  proxyMode: 'system',
  proxyURL: '',
  proxyNoProxy: DEFAULT_PROXY_NO_PROXY,
  proxyUsername: '',
  proxyPassword: '',
  proxyPasswordSaved: false,
  clearProxyPassword: false,
  language: 'zh-CN',
}

export function normalizeCloseButtonAction(value: unknown): CloseButtonAction {
  return value === 'exit' ? 'exit' : 'tray'
}

export function normalizeDebug(value: unknown): boolean {
  return value === true
}

export function normalizeWebviewGpu(value: unknown): WebviewGpu {
  return value === 'always' ? 'always' : 'never'
}

export function normalizeLogDir(value: unknown): string {
  return typeof value === 'string' ? value.trim() : ''
}

export function normalizeMaxPoolSize(value: unknown): number {
  const parsed = typeof value === 'number' ? value : Number(value)
  if (!Number.isFinite(parsed) || parsed < 1) return DEFAULT_TERMINAL_POOL_SIZE
  return Math.floor(parsed)
}

export function normalizeLogRetentionDays(value: unknown): number {
  const parsed = typeof value === 'number' ? value : Number(value)
  if (!Number.isFinite(parsed) || parsed < 1) return 30
  if (parsed > 3650) return 3650
  return Math.floor(parsed)
}

export function normalizeProxyMode(value: unknown): NetworkProxyMode {
  if (value === 'direct' || value === 'manual' || value === 'system') return value
  return 'system'
}

export function normalizeProxyText(value: unknown): string {
  return typeof value === 'string' ? value.trim() : ''
}

export function settingEntry(key: string, value: unknown): SettingInput {
  const valueType = value === null ? 'null' : Array.isArray(value) ? 'array' : typeof value === 'object' ? 'object' : typeof value
  return { key, namespace: key.split('.')[0], value: JSON.stringify(value), value_type: valueType, version: 1 }
}

export function settingValue<T>(settings: { [_ in string]?: Setting }, key: string, fallback: T): T {
  const setting = settings[key]
  if (setting === undefined) return fallback
  return JSON.parse(setting.value) as T
}

function parseKeywordHighlight(settings: { [_ in string]?: Setting }): Pick<GeneralSettings, 'keywordHighlightEnabled' | 'keywordHighlightCaseInsensitive' | 'keywordHighlightRules'> {
  const keyword = normalizeKeywordHighlightSettings(settingValue(settings, 'terminal.keyword_highlight', DEFAULT_KEYWORD_HIGHLIGHT_SETTINGS))
  return { keywordHighlightEnabled: keyword.enabled, keywordHighlightCaseInsensitive: keyword.caseInsensitive, keywordHighlightRules: keyword.rules }
}

export function normalizeGeneral(settings: GeneralSettings): GeneralSettings {
  const uiFontFamily = normalizeUIFontFamily(settings.uiFontFamily)
  return {
    ...settings,
    maxPoolSize: normalizeMaxPoolSize(settings.maxPoolSize),
    defaultKeepAlive: normalizeKeepAliveSeconds(settings.defaultKeepAlive),
    shellProtection: normalizeShellProtection(settings.shellProtection),
    uiFontFamily,
    uiFontFallbackFamily: normalizeUIFontFallbackFamily(settings.uiFontFallbackFamily, uiFontFamily),
    uiFontSize: clampUIFontSize(settings.uiFontSize),
    rightClickAction: normalizeTerminalRightClickAction(settings.rightClickAction),
    copyOnSelect: normalizeCopyOnSelect(settings.copyOnSelect),
    scrollbackLines: normalizeScrollbackLines(settings.scrollbackLines),
    autoReconnect: normalizeAutoReconnect(settings.autoReconnect),
    restoreTabsOnStartup: normalizeRestoreTabsOnStartup(settings.restoreTabsOnStartup),
    renderer: normalizeTerminalRenderer(settings.renderer),
    historyPredict: normalizeHistoryPredict(settings.historyPredict),
    autoCloseTerminalOnExit: normalizeAutoCloseTerminalOnExit(settings.autoCloseTerminalOnExit),
    localShell: String(settings.localShell ?? ''),
    localShellArgs: String(settings.localShellArgs ?? ''),
    localShellCwd: String(settings.localShellCwd ?? ''),
    localShellLogin: settings.localShellLogin !== false,
    keywordHighlightEnabled: settings.keywordHighlightEnabled === true,
    keywordHighlightCaseInsensitive: settings.keywordHighlightCaseInsensitive !== false,
    keywordHighlightRules: normalizeKeywordHighlightSettings({
      enabled: settings.keywordHighlightEnabled,
      rules: settings.keywordHighlightRules,
    }).rules,
    closeButtonAction: normalizeCloseButtonAction(settings.closeButtonAction),
    debug: normalizeDebug(settings.debug), webviewGpu: normalizeWebviewGpu(settings.webviewGpu),
    logDir: normalizeLogDir(settings.logDir),
    logRetentionDays: normalizeLogRetentionDays(settings.logRetentionDays),
    proxyMode: normalizeProxyMode(settings.proxyMode),
    proxyURL: normalizeProxyText(settings.proxyURL),
    proxyNoProxy: normalizeProxyText(settings.proxyNoProxy),
    proxyUsername: normalizeProxyText(settings.proxyUsername),
    proxyPassword: typeof settings.proxyPassword === 'string' ? settings.proxyPassword : '',
    proxyPasswordSaved: settings.proxyPasswordSaved === true,
    clearProxyPassword: settings.clearProxyPassword === true,
    language: settings.language === 'en' ? 'en' : 'zh-CN',
  }
}

export function parseGeneral(settings: { [_ in string]?: Setting }): GeneralSettings {
  const uiFontFamily = normalizeUIFontFamily(settingValue(settings, 'appearance.ui_font_family', DEFAULT_UI_FONT_FAMILY))
  return normalizeGeneral({
    maxPoolSize: settingValue(settings, 'terminal.max_pool_size', DEFAULT_TERMINAL_POOL_SIZE),
    defaultKeepAlive: settingValue(settings, 'terminal.default_keep_alive', DEFAULT_KEEP_ALIVE_SECONDS),
    shellProtection: settingValue(settings, SHELL_PROTECTION_SETTING_KEY, DEFAULT_SHELL_PROTECTION),
    defaultTermType: settingValue(settings, 'terminal.default_term_type', 'xterm-256color'),
    rightClickAction: settingValue(settings, 'terminal.right_click_action', 'menu'),
    copyOnSelect: settingValue(settings, 'terminal.copy_on_select', false),
    scrollbackLines: settingValue(settings, 'terminal.scrollback_lines', DEFAULT_TERMINAL_SCROLLBACK_LINES),
    autoReconnect: settingValue(settings, 'terminal.auto_reconnect', false),
    restoreTabsOnStartup: settingValue(settings, 'terminal.restore_tabs_on_startup', true),
    renderer: settingValue(settings, 'terminal.renderer', DEFAULT_TERMINAL_RENDERER),
    historyPredict: settingValue(settings, 'terminal.history_predict', false),
    autoCloseTerminalOnExit: settingValue(settings, 'terminal.auto_close_terminal_on_exit', false),
    localShell: settingValue(settings, 'terminal.local_shell', ''),
    localShellArgs: settingValue(settings, 'terminal.local_shell_args', ''),
    localShellCwd: settingValue(settings, 'terminal.local_shell_cwd', ''),
    localShellLogin: settingValue(settings, 'terminal.local_shell_login', true),
    ...parseKeywordHighlight(settings),
    uiFontFamily, uiFontFallbackFamily: settingValue(settings, 'appearance.ui_font_fallback_family', DEFAULT_UI_FONT_FALLBACK_FAMILY),
    uiFontSize: settingValue(settings, 'appearance.ui_font_size', DEFAULT_UI_FONT_SIZE),
    closeButtonAction: settingValue(settings, 'application.close_button_action', 'tray'),
    debug: settingValue(settings, 'application.debug', false), webviewGpu: settingValue(settings, 'application.webview_gpu', 'never'),
    logDir: settingValue(settings, 'application.log_dir', ''),
    logRetentionDays: settingValue(settings, 'application.log_retention_days', 30),
    proxyMode: settingValue(settings, 'application.proxy_mode', 'system'),
    proxyURL: settingValue(settings, 'application.proxy_url', ''),
    proxyNoProxy: settingValue(settings, 'application.proxy_no_proxy', DEFAULT_PROXY_NO_PROXY),
    proxyUsername: settingValue(settings, 'application.proxy_username', ''),
    proxyPassword: '',
    proxyPasswordSaved: Boolean(settingValue(settings, 'application.proxy_password_saved', false)),
    clearProxyPassword: false,
    language: (settingValue<string>(settings, LANGUAGE_SETTING_KEY, 'zh-CN') === 'en' ? 'en' : 'zh-CN'),
  })
}

export function applyGeneral(settings: GeneralSettings) {
  applyUIFont({ family: settings.uiFontFamily, fallbackFamily: settings.uiFontFallbackFamily, size: settings.uiFontSize })
  useTerminalBehaviorStore.getState().setSettings({ rightClickAction: settings.rightClickAction, copyOnSelect: settings.copyOnSelect, scrollbackLines: settings.scrollbackLines, autoReconnect: settings.autoReconnect, restoreTabsOnStartup: settings.restoreTabsOnStartup, renderer: settings.renderer, historyPredict: settings.historyPredict, autoCloseTerminalOnExit: settings.autoCloseTerminalOnExit })
  useAppStore.getState().setMaxPoolSize(settings.maxPoolSize)
  useTerminalKeywordHighlightStore.getState().setSettings({
    enabled: settings.keywordHighlightEnabled,
    caseInsensitive: settings.keywordHighlightCaseInsensitive,
    rules: settings.keywordHighlightRules,
  })
  useLanguageStore.getState().hydrateLanguage(settings.language)
}

export function applyPreview(preview: GeneralPreview) {
  if (preview.uiFontFamily && preview.uiFontFallbackFamily && preview.uiFontSize !== undefined) {
    applyUIFont({ family: preview.uiFontFamily, fallbackFamily: preview.uiFontFallbackFamily, size: preview.uiFontSize })
  }
}

export function emitSettingsEvent(name: string, data?: unknown) {
  void Events.Emit(name, data).catch((error: unknown) => logger.error(`emit ${name} failed`, error))
}

export async function loadPersistedGeneral() {
  return parseGeneral(await SettingService.GetMany(generalSettingKeys))
}

export async function persistGeneral(settings: GeneralSettings) {
  const normalized = normalizeGeneral(settings)
  await SettingService.SetMany([
    settingEntry('terminal.max_pool_size', normalized.maxPoolSize), settingEntry('terminal.default_keep_alive', normalized.defaultKeepAlive), settingEntry(SHELL_PROTECTION_SETTING_KEY, normalized.shellProtection),
    settingEntry('terminal.default_term_type', normalized.defaultTermType), settingEntry('terminal.right_click_action', normalized.rightClickAction),
    settingEntry('terminal.copy_on_select', normalized.copyOnSelect), settingEntry('terminal.scrollback_lines', normalized.scrollbackLines), settingEntry('terminal.auto_reconnect', normalized.autoReconnect), settingEntry('terminal.restore_tabs_on_startup', normalized.restoreTabsOnStartup), settingEntry('terminal.renderer', normalized.renderer), settingEntry('terminal.history_predict', normalized.historyPredict), settingEntry('terminal.auto_close_terminal_on_exit', normalized.autoCloseTerminalOnExit), settingEntry('terminal.local_shell', normalized.localShell), settingEntry('terminal.local_shell_args', normalized.localShellArgs), settingEntry('terminal.local_shell_cwd', normalized.localShellCwd), settingEntry('terminal.local_shell_login', normalized.localShellLogin), settingEntry('terminal.keyword_highlight', { enabled: normalized.keywordHighlightEnabled, caseInsensitive: normalized.keywordHighlightCaseInsensitive, rules: normalized.keywordHighlightRules }), settingEntry('appearance.ui_font_family', normalized.uiFontFamily),
    settingEntry('appearance.ui_font_fallback_family', normalized.uiFontFallbackFamily), settingEntry('appearance.ui_font_size', normalized.uiFontSize),
    settingEntry('application.close_button_action', normalized.closeButtonAction),
    settingEntry('application.debug', normalized.debug), settingEntry('application.webview_gpu', normalized.webviewGpu),
    settingEntry('application.log_dir', normalized.logDir),
    settingEntry('application.log_retention_days', normalized.logRetentionDays),
    settingEntry('application.proxy_mode', normalized.proxyMode),
    settingEntry('application.proxy_url', normalized.proxyURL),
    settingEntry('application.proxy_no_proxy', normalized.proxyNoProxy),
    settingEntry('application.proxy_username', normalized.proxyUsername),
    settingEntry('application.proxy_password', resolveProxyPasswordWrite(normalized)),
    settingEntry(LANGUAGE_SETTING_KEY, normalized.language),
  ])
  await TerminalService.SetMaxSize(normalized.maxPoolSize)
}

/** Empty keeps the existing secret; null clears it; non-empty stores the exact password. */
export function resolveProxyPasswordWrite(settings: Pick<GeneralSettings, 'proxyPassword' | 'clearProxyPassword'>): string | null {
  if (settings.clearProxyPassword) return null
  return typeof settings.proxyPassword === 'string' ? settings.proxyPassword : ''
}
