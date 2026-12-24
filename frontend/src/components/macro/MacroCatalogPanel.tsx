import { useCallback } from 'react'
import { MacroCatalogView } from '@/components/macro/MacroCatalogView'
import { MacroEditorDialog } from '@/components/macro/MacroEditorDialog'
import { requestConfirm } from '@/lib/confirmDialog'
import { executeMacroOnActiveTerminal } from '@/lib/executeMacro'
import { logger } from '@/lib/logger'
import { t } from '@/i18n'
import { useMacroCatalog } from '@/hooks/useMacroCatalog'
import { useMacroEditorState } from '@/hooks/useMacroEditorState'
import type { MacroExecutionInput } from '@/lib/executeMacro'
import type { MacroGroupItem, MacroItem } from '@/lib/macroCatalog'

interface Props {
  title: string
  sourceLabel: string
  requireTerminalSurface?: boolean
  showRefresh?: boolean
}

function useExecuteAction(requireTerminalSurface: boolean | undefined, setActionError: (error: string) => void) {
  return useCallback((macro: MacroExecutionInput) => {
    setActionError('')
    void executeMacroOnActiveTerminal(macro, { requireTerminalSurface }).catch((error: unknown) => {
      const message = error instanceof Error ? error.message : String(error)
      setActionError(t('执行宏失败: ${}', message))
      logger.error('execute macro failed', error)
    })
  }, [requireTerminalSurface, setActionError])
}

function useEditorSubmit(
  catalog: ReturnType<typeof useMacroCatalog>,
  editor: ReturnType<typeof useMacroEditorState>,
) {
  return useCallback(async () => {
    if (!editor.request) return
    if (editor.request.kind === 'group') await catalog.saveGroup(editor.groupDraft)
    else await catalog.saveMacro(editor.draft)
    editor.close()
  }, [catalog, editor])
}

function useRemovalActions(catalog: ReturnType<typeof useMacroCatalog>) {
  const removeMacro = useCallback(async (macro: MacroItem) => {
    const confirmed = await requestConfirm({
      title: t('删除宏'), description: t('确认删除宏「${}」？此操作不可撤销。', macro.name),
      confirmLabel: t('删除'), cancelLabel: t('取消'), destructive: true,
    })
    if (!confirmed) return
    await catalog.deleteMacro(macro.id).catch((error: unknown) => { logger.error('delete macro failed', error) })
  }, [catalog])
  const removeGroup = useCallback(async (group: MacroGroupItem) => {
    const count = catalog.macros.filter((macro) => macro.groupId === group.id).length
    const confirmed = await requestConfirm({
      title: t('删除宏分组'),
      description: t('删除分组「${}」后，其中 ${} 个宏将移入默认分组。', group.name, count),
      confirmLabel: t('删除'), cancelLabel: t('取消'), destructive: true,
    })
    if (!confirmed) return
    await catalog.deleteGroup(group.id).catch((error: unknown) => { logger.error('delete macro group failed', error) })
  }, [catalog])
  return { removeMacro, removeGroup }
}

export function MacroCatalogPanel(props: Props) {
  const catalog = useMacroCatalog(props.sourceLabel)
  const editor = useMacroEditorState(catalog.groups)
  const onExecute = useExecuteAction(props.requireTerminalSurface, catalog.setActionError)
  const submit = useEditorSubmit(catalog, editor)
  const removal = useRemovalActions(catalog)
  const openMacro = useCallback((macro?: MacroItem, groupId?: string) => {
    catalog.setActionError('')
    editor.openMacro(macro, groupId)
  }, [catalog.setActionError, editor.openMacro])
  const openGroup = useCallback((group?: MacroGroupItem) => {
    catalog.setActionError('')
    editor.openGroup(group)
  }, [catalog.setActionError, editor.openGroup])
  const moveMacro = useCallback((macroID: string, groupID: string) => {
    catalog.setActionError('')
    void catalog.moveMacro(macroID, groupID).catch((error: unknown) => { logger.error('move macro failed', error) })
  }, [catalog])
  return <>
    <MacroCatalogView title={props.title} groups={catalog.groups} macros={catalog.macros}
      loading={catalog.loading} busy={catalog.mutationBusy} error={catalog.error}
      actionError={editor.request ? '' : catalog.actionError} showRefresh={props.showRefresh}
      onRefresh={() => { void catalog.reload() }} onExecute={onExecute}
      onMoveMacro={moveMacro}
      onNewMacro={(groupId) => openMacro(undefined, groupId)} onNewGroup={() => openGroup()}
      onEditMacro={(macro) => openMacro(macro)} onDeleteMacro={(macro) => { void removal.removeMacro(macro) }}
      onEditGroup={(group) => openGroup(group)} onDeleteGroup={(group) => { void removal.removeGroup(group) }} />
    <MacroEditorDialog request={editor.request} draft={editor.draft} groupDraft={editor.groupDraft}
      groups={catalog.groups} error={editor.error || catalog.actionError} busy={catalog.mutationBusy}
      onClose={() => { editor.close(); catalog.setActionError('') }} onDraftChange={editor.patchDraft}
      onGroupDraftChange={editor.patchGroupDraft} onSubmitMacro={submit} onSubmitGroup={submit}
      onValidationError={editor.setError} />
  </>
}
