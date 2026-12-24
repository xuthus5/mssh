import { useCallback, useMemo, useRef } from 'react'
import { defaultMacroGroupID } from '@/lib/macroCatalog'
import { useMacroCatalogLoader } from '@/hooks/useMacroCatalogLoader'
import { useMacroCatalogMutations } from '@/hooks/useMacroCatalogMutations'
import { useMacroMutationState } from '@/lib/macroMutationCoordinator'

export interface MacroDraft {
  id?: string
  name: string
  shortcut: string
  command: string
  filePath: string
  groupId: string
  delayMs: number
  sortOrder: number
}

export interface MacroGroupDraft {
  id?: string
  name: string
  sortOrder: number
}

export function useMacroCatalog(sourceLabel = 'macros') {
  const actionActive = useRef(false)
  const source = useRef(Symbol(sourceLabel)).current
  const state = useMacroCatalogLoader(sourceLabel, source, actionActive)
  const macroMap = useMemo(() => new Map(state.macros.map((macro) => [macro.id, macro])), [state.macros])
  const mutations = useMacroCatalogMutations({ reload: state.reload, waitForLoad: state.waitForLoad, source, macroMap })
  const mutationBusy = useMacroMutationState((current) => current.busy)
  const runAction = useCallback(<T,>(operation: () => Promise<T>) => {
    actionActive.current = true
    return operation().finally(() => { actionActive.current = false })
  }, [])

  return {
    ...state,
    actionError: mutations.actionError,
    setActionError: mutations.setActionError,
    mutationBusy,
    defaultGroupID: defaultMacroGroupID(state.groups),
    saveMacro: (draft: MacroDraft) => runAction(() => mutations.saveMacro(draft)),
    moveMacro: (macroID: string, groupID: string) => runAction(() => mutations.moveMacro(macroID, groupID)),
    deleteMacro: (id: string) => runAction(() => mutations.deleteMacro(id)),
    saveGroup: (draft: MacroGroupDraft) => runAction(() => mutations.saveGroup(draft)),
    deleteGroup: (id: string) => runAction(() => mutations.deleteGroup(id)),
  }
}
