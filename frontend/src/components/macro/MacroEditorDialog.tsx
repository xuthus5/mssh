import { useEffect, useState } from 'react'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { MacroEditorFields, MacroEditorFooter, MacroGroupFields } from '@/components/macro/MacroEditorFields'
import type { MacroDraft, MacroGroupDraft } from '@/hooks/useMacroCatalog'
import type { MacroEditorRequest } from '@/hooks/useMacroEditorState'
import { t } from '@/i18n'
import type { MacroGroupItem } from '@/lib/macroCatalog'

interface Props {
  request: MacroEditorRequest | null
  draft: MacroDraft
  groupDraft: MacroGroupDraft
  groups: readonly MacroGroupItem[]
  error: string
  busy: boolean
  onClose: () => void
  onDraftChange: (patch: Partial<MacroDraft>) => void
  onGroupDraftChange: (patch: Partial<MacroGroupDraft>) => void
  onSubmitMacro: (draft: MacroDraft) => Promise<void>
  onSubmitGroup: (draft: MacroGroupDraft) => Promise<void>
  onValidationError: (message: string) => void
}

export function MacroEditorDialog(props: Props) {
  const [pending, setPending] = useState(false)
  const request = props.request
  useEffect(() => { if (!request) setPending(false) }, [request])
  if (!request) return null
  const isGroup = request.kind === 'group'
  const editing = Boolean(isGroup ? request.group : request.macro)
  const submit = async () => {
    if (pending || props.busy) return
    if (isGroup) {
      if (!props.groupDraft.name.trim()) return props.onValidationError(t('分组名称不能为空'))
      setPending(true)
      try { await props.onSubmitGroup(props.groupDraft) } catch { return } finally { setPending(false) }
      return
    }
    if (!props.draft.name.trim()) return props.onValidationError(t('宏名称不能为空'))
    if (!props.draft.command.trim() && !props.draft.filePath.trim()) return props.onValidationError(t('宏命令或本地文件不能为空'))
    setPending(true)
    try { await props.onSubmitMacro(props.draft) } catch { return } finally { setPending(false) }
  }
  return <Dialog open onOpenChange={(open) => { if (!open && !pending) props.onClose() }}>
    <DialogContent showCloseButton={!pending} className="sm:max-w-xl">
      <DialogHeader>
        <DialogTitle>{isGroup ? (editing ? t('编辑宏分组') : t('新建宏分组')) : (editing ? t('编辑宏') : t('新建宏'))}</DialogTitle>
        <DialogDescription>{isGroup ? t('分组用于整理宏目录，组内宏仍保持独立执行。') : t('支持多行命令或本地脚本文件，执行时仅在末尾补回车并整段发送。')}</DialogDescription>
      </DialogHeader>
      {isGroup ? <MacroGroupFields draft={props.groupDraft} busy={pending || props.busy} onChange={props.onGroupDraftChange} />
        : <MacroEditorFields draft={props.draft} groups={props.groups} busy={pending || props.busy} onChange={props.onDraftChange} />}
      {props.error ? <p role="alert" className="rounded-lg border border-destructive/30 bg-destructive/10 p-2 text-xs text-destructive">{props.error}</p> : null}
      <MacroEditorFooter busy={pending || props.busy} editing={editing} disabled={false}
        onCancel={props.onClose} onSubmit={() => { void submit() }} />
    </DialogContent>
  </Dialog>
}
