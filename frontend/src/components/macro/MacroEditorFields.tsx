import { Button } from '@/components/ui/button'
import { DialogFooter } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { LabeledSelect } from '@/components/ui/labeled-select'
import { Spinner } from '@/components/ui/spinner'
import { Textarea } from '@/components/ui/textarea'
import { MacroFilePicker } from '@/components/macro/MacroFilePicker'
import { t } from '@/i18n'
import type { MacroGroupItem } from '@/lib/macroCatalog'
import type { MacroDraft, MacroGroupDraft } from '@/hooks/useMacroCatalog'

interface MacroFieldsProps {
  draft: MacroDraft
  groups: readonly MacroGroupItem[]
  busy: boolean
  onChange: (patch: Partial<MacroDraft>) => void
}

export function MacroEditorFields({ draft, groups, busy, onChange }: MacroFieldsProps) {
  const groupOptions = groups.map((group) => ({ value: group.id, label: group.name }))
  return <div className="flex flex-col gap-3">
    <label className="flex flex-col gap-1.5 text-xs font-medium text-muted-foreground">{t('名称')}
      <Input autoFocus disabled={busy} value={draft.name} maxLength={128}
        onChange={(event) => onChange({ name: event.target.value })} />
    </label>
    <label className="flex flex-col gap-1.5 text-xs font-medium text-muted-foreground">{t('分组')}
      <LabeledSelect ariaLabel={t('分组')} disabled={busy} value={draft.groupId}
        options={groupOptions} onValueChange={(groupId) => onChange({ groupId })} />
    </label>
    <label className="flex flex-col gap-1.5 text-xs font-medium text-muted-foreground">{t('快捷键 (可选)')}
      <Input disabled={busy} value={draft.shortcut} maxLength={64}
        onChange={(event) => onChange({ shortcut: event.target.value })} />
    </label>
    <MacroFilePicker value={draft.filePath} busy={busy} onChange={(filePath) => onChange({ filePath })} />
    <label className="flex flex-col gap-1.5 text-xs font-medium text-muted-foreground">{t('命令')}
      <Textarea aria-label={t('命令')} disabled={busy} value={draft.command} rows={9} maxLength={32768}
        className="min-h-40 resize-y font-mono text-xs"
        placeholder={t('例如：cd /srv/app\n./run.sh')}
        onChange={(event) => onChange({ command: event.target.value })} />
      <span className="text-xs font-normal text-muted-foreground">{t('支持多行，执行时作为一段脚本一次发送。')}</span>
    </label>
  </div>
}

interface GroupFieldsProps {
  draft: MacroGroupDraft
  busy: boolean
  onChange: (patch: Partial<MacroGroupDraft>) => void
}

export function MacroGroupFields({ draft, busy, onChange }: GroupFieldsProps) {
  return <label className="flex flex-col gap-1.5 text-xs font-medium text-muted-foreground">{t('分组名称')}
    <Input autoFocus disabled={busy} value={draft.name} maxLength={128}
      placeholder={t('例如：发布流程')} onChange={(event) => onChange({ name: event.target.value })} />
  </label>
}

interface FooterProps {
  busy: boolean
  editing: boolean
  disabled: boolean
  onCancel: () => void
  onSubmit: () => void
}

export function MacroEditorFooter({ busy, editing, disabled, onCancel, onSubmit }: FooterProps) {
  return <DialogFooter><Button type="button" variant="outline" disabled={busy} onClick={onCancel}>{t('取消')}</Button>
    <Button type="button" disabled={busy || disabled} onClick={onSubmit}>
      {busy ? <Spinner data-icon="inline-start" /> : null}{editing ? t('保存') : t('创建')}</Button></DialogFooter>
}
