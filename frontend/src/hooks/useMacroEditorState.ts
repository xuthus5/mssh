import { useEffect, useState } from 'react'
import { t } from '@/i18n'
import { defaultMacroGroupID, type MacroGroupItem, type MacroItem } from '@/lib/macroCatalog'
import type { MacroDraft, MacroGroupDraft } from '@/hooks/useMacroCatalog'

export type MacroEditorRequest =
  | { kind: 'macro'; macro?: MacroItem; groupId?: string }
  | { kind: 'group'; group?: MacroGroupItem }

export function emptyMacroDraft(groups: readonly MacroGroupItem[], groupId?: string): MacroDraft {
  const defaultID = defaultMacroGroupID(groups)
  return { name: '', shortcut: '', command: '', filePath: '', groupId: groupId ?? defaultID, delayMs: 0, sortOrder: 0 }
}

export function macroDraftFrom(macro: MacroItem): MacroDraft {
  return {
    id: macro.id, name: macro.name, shortcut: macro.shortcut, command: macro.command, filePath: macro.filePath,
    groupId: macro.groupId, delayMs: macro.delayMs, sortOrder: macro.sortOrder,
  }
}

export function emptyGroupDraft(): MacroGroupDraft {
  return { name: '', sortOrder: 0 }
}

export function useMacroEditorState(groups: readonly MacroGroupItem[]) {
  const [request, setRequest] = useState<MacroEditorRequest | null>(null)
  const [draft, setDraft] = useState<MacroDraft>(emptyMacroDraft(groups))
  const [groupDraft, setGroupDraft] = useState<MacroGroupDraft>(emptyGroupDraft())
  const [error, setError] = useState('')

  useEffect(() => {
    if (request?.kind !== 'macro' || request.macro) return
    setDraft((current) => groups.some((group) => group.id === current.groupId)
      ? current
      : { ...current, groupId: defaultMacroGroupID(groups) })
  }, [groups, request])

  const openMacro = (macro?: MacroItem, groupId?: string) => {
    setError('')
    setDraft(macro ? macroDraftFrom(macro) : emptyMacroDraft(groups, groupId))
    setRequest({ kind: 'macro', macro, groupId })
  }
  const openGroup = (group?: MacroGroupItem) => {
    setError('')
    setGroupDraft(group ? { id: group.id, name: group.name, sortOrder: group.sortOrder } : emptyGroupDraft())
    setRequest({ kind: 'group', group })
  }
  const close = () => { setRequest(null); setError('') }
  const patchDraft = (patch: Partial<MacroDraft>) => setDraft((current) => ({ ...current, ...patch }))
  const patchGroupDraft = (patch: Partial<MacroGroupDraft>) => setGroupDraft((current) => ({ ...current, ...patch }))
  const validate = () => {
    if (request?.kind === 'group') {
      if (!groupDraft.name.trim()) { setError(t('分组名称不能为空')); return false }
      return true
    }
    if (!draft.name.trim()) { setError(t('宏名称不能为空')); return false }
    if (!draft.command.trim() && !draft.filePath.trim()) { setError(t('宏命令或本地文件不能为空')); return false }
    return true
  }
  return {
    request, draft, groupDraft, error, setError, setDraft, setGroupDraft,
    openMacro, openGroup, close, patchDraft, patchGroupDraft, validate,
  }
}
