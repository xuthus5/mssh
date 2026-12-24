import { useCallback, useState } from 'react'
import { t } from '@/i18n'
import { emitMacroCatalogChanged, runMacroMutation } from '@/lib/macroMutationCoordinator'
import { MacroService } from '@/lib/wails'
import type { MacroDraft, MacroGroupDraft } from '@/hooks/useMacroCatalog'
import type { MacroItem } from '@/lib/macroCatalog'

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error)
}

function numericID(value: string | undefined): number {
  const parsed = Number(value ?? 0)
  return Number.isSafeInteger(parsed) && parsed > 0 ? parsed : 0
}

interface MutationOptions {
  reload: (options?: { allowDuringAction?: boolean; allowDuringMutation?: boolean }) => Promise<void>
  waitForLoad?: () => Promise<void>
  source: symbol
  macroMap: ReadonlyMap<string, MacroItem>
}

export function useMacroCatalogMutations(options: MutationOptions) {
  const [actionError, setActionError] = useState('')
  const mutate = useCallback(async <T,>(errorPrefix: string, operation: () => Promise<T>): Promise<T> => {
    return runCatalogMutation({ options, errorPrefix, operation, setActionError })
  }, [options])
  const saveMacro = useCallback((draft: MacroDraft) => mutate('保存宏失败', async () => {
    const input = {
      id: numericID(draft.id), name: draft.name.trim(),
      command: draft.command.replace(/\r\n?/g, '\n'), shortcut: draft.shortcut.trim(),
      file_path: draft.filePath.trim(),
      group_id: numericID(draft.groupId), delay_ms: draft.delayMs, sort_order: draft.sortOrder,
    }
    if (input.id > 0) await MacroService.Update(input)
    else await MacroService.Create(input)
  }), [mutate])

  const deleteMacro = useCallback((id: string) => mutate('删除宏失败', async () => {
    await MacroService.Delete(Number(id))
  }), [mutate])

  const moveMacro = useCallback((macroID: string, groupID: string) => mutate('移动宏失败', async () => {
    const macro = options.macroMap.get(macroID)
    if (!macro) throw new Error('macro not found')
    if (macro.groupId === groupID) return
    await MacroService.Update({
      id: numericID(macro.id), name: macro.name, command: macro.command, file_path: macro.filePath,
      shortcut: macro.shortcut,
      group_id: numericID(groupID), delay_ms: macro.delayMs, sort_order: macro.sortOrder,
    })
  }), [mutate, options.macroMap])

  const saveGroup = useCallback((draft: MacroGroupDraft) => {
    if (draft.id && numericID(draft.id) === 0) {
      return mutate('保存分组失败', async () => { throw new Error('invalid macro group id') })
    }
    return mutate('保存分组失败', async () => {
      const input = { id: numericID(draft.id), name: draft.name.trim(), sort_order: draft.sortOrder }
      if (input.id > 0) await MacroService.UpdateGroup(input)
      else await MacroService.CreateGroup(input)
    })
  }, [mutate])

  const deleteGroup = useCallback((id: string) => mutate('删除分组失败', async () => {
    await MacroService.DeleteGroup(Number(id))
  }), [mutate])

  return { actionError, setActionError, saveMacro, moveMacro, deleteMacro, saveGroup, deleteGroup }
}

interface CatalogMutationRequest<T> {
  options: MutationOptions
  errorPrefix: string
  operation: () => Promise<T>
  setActionError: (error: string) => void
}

async function runCatalogMutation<T>(request: CatalogMutationRequest<T>): Promise<T> {
  const { options, errorPrefix, operation, setActionError } = request
  setActionError('')
  try {
    return await runMacroMutation(async () => {
      const pendingLoad = options.waitForLoad?.()
      if (pendingLoad) await pendingLoad
      const result = await operation()
      await options.reload({ allowDuringAction: true, allowDuringMutation: true })
      emitMacroCatalogChanged(options.source)
      return result
    })
  } catch (error: unknown) {
    const message = errorMessage(error)
    setActionError(t('${}: ${}', t(errorPrefix), message))
    throw error instanceof Error ? error : new Error(message)
  }
}
