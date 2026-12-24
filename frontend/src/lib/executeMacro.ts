import { MacroService } from '@/lib/wails'
import { recordCommand } from '@/lib/commandHistory'
import { toast } from '@/components/ui/toast'
import { t } from '@/i18n'
import { useAppStore, type Tab } from '@/store/appStore'

export interface ExecuteMacroOptions {
  /** When true, only execute if the active surface is a terminal tab (sidebar). */
  requireTerminalSurface?: boolean
}

export interface MacroExecutionTarget {
  id: string | number
  command?: string
}

export type MacroExecutionInput = string | MacroExecutionTarget

function isTerminalTab(tab: Tab | undefined): tab is Extract<Tab, { type: 'terminal' }> {
  return Boolean(tab && tab.type === 'terminal')
}

function resolveActiveTerminalTab(requireTerminalSurface: boolean) {
  const state = useAppStore.getState()
  const surface = state.activeSurface
  if (surface?.type === 'terminal') {
    const active = state.tabs.find((item) => item.id === surface.id)
    return isTerminalTab(active) ? active : undefined
  }
  if (requireTerminalSurface) return undefined
  return state.tabs.find((item): item is Extract<Tab, { type: 'terminal' }> => item.type === 'terminal')
}

function resolveTargetTerminalID(tab: Extract<Tab, { type: 'terminal' }>) {
  const state = useAppStore.getState()
  const paneID = state.activePaneId
  if (!paneID) return tab.terminalId
  if (paneID === tab.terminalId) return paneID
  if ((tab.splitPaneIDs ?? []).includes(paneID)) return paneID
  return tab.terminalId
}

/** Send a macro/command to the active terminal pane with commercial failure feedback. */
export async function executeMacroOnActiveTerminal(
  macro: MacroExecutionInput,
  options: ExecuteMacroOptions = {},
): Promise<void> {
  const requireTerminalSurface = options.requireTerminalSurface === true
  const tab = resolveActiveTerminalTab(requireTerminalSurface)
  if (!tab) {
    toast(t('请先连接终端后再执行宏'), 'info')
    return
  }
  const terminalID = resolveTargetTerminalID(tab)
  const status = useAppStore.getState().connectionStatus[terminalID]
  if (status !== 'connected') {
    toast(t('当前终端未连接，无法执行宏'), 'warning')
    return
  }
  try {
    if (typeof macro === 'string') await MacroService.Execute(terminalID, macro)
    else await MacroService.ExecuteByID(terminalID, Number(macro.id))
    const command = typeof macro === 'string' ? macro : macro.command ?? ''
    if (command) recordCommand(tab.sessionId, command)
    // Return keyboard focus to the terminal so a following Enter does not
    // re-trigger the sidebar/workspace macro item that was just clicked.
    useAppStore.getState().terminalPool.get(terminalID)?.terminal?.focus()
    toast(t('宏已发送到活动终端'), 'success')
  } catch (error: unknown) {
    // Callers with fixed surfaces own execute failures.
    throw error instanceof Error ? error : new Error(String(error))
  }
}
