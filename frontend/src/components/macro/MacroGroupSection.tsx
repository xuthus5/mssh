import { ChevronDown, ChevronRight, Folder, FolderOpen, Pencil, Play, Plus, Trash2 } from 'lucide-react'
import type { DragEventHandler, ReactNode } from 'react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { t } from '@/i18n'
import { MACRO_DRAG_TYPE, setDragPayload } from '@/lib/dragDrop'
import type { MacroExecutionInput } from '@/lib/executeMacro'
import { macroLineCount, macroPreview, type MacroGroupItem, type MacroItem } from '@/lib/macroCatalog'

interface Props {
  group: MacroGroupItem
  macros: MacroItem[]
  expanded: boolean
  busy: boolean
  onToggle: () => void
  onExecute: (macro: MacroExecutionInput) => void
  onNewMacro: (groupId: string) => void
  onEditMacro: (macro: MacroItem) => void
  onDeleteMacro: (macro: MacroItem) => void
  onEditGroup: (group: MacroGroupItem) => void
  onDeleteGroup: (group: MacroGroupItem) => void
  dragOver?: boolean
  onDragOver?: DragEventHandler<HTMLDivElement>
  onDragLeave?: DragEventHandler<HTMLDivElement>
  onDrop?: DragEventHandler<HTMLDivElement>
}

export function MacroGroupSection(props: Props) {
  const { group, macros, expanded, busy } = props
  return <div role="treeitem" aria-expanded={expanded} aria-label={t('宏分组 ${}', group.name)}
    onDragOver={props.onDragOver} onDragLeave={props.onDragLeave} onDrop={props.onDrop}
    className={`rounded-lg transition-colors ${props.dragOver ? 'bg-primary/10 ring-1 ring-primary/40' : ''}`}>
    <GroupHeader {...props} />
    {expanded ? <div role="group" className="ml-3 border-l border-border/70 pl-1.5">
      {macros.length === 0 ? <p className="px-2 py-2 text-xs text-muted-foreground">{t('该分组暂无宏')}</p>
        : macros.map((macro) => <MacroRow key={macro.id} macro={macro} busy={busy}
          onExecute={props.onExecute} onEdit={props.onEditMacro} onDelete={props.onDeleteMacro} />)}
    </div> : null}
  </div>
}

function GroupHeader(props: Props) {
  const { group, macros, expanded, busy } = props
  const Chevron = expanded ? ChevronDown : ChevronRight
  const FolderIcon = expanded ? FolderOpen : Folder
  return <div className="group flex items-center gap-0.5 rounded-lg px-1 py-1 hover:bg-muted/50">
    <button type="button" className="flex min-w-0 flex-1 items-center gap-1.5 rounded px-1 py-0.5 text-left text-xs font-medium focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/50"
      aria-label={t('${}宏分组 ${}', expanded ? t('收起') : t('展开'), group.name)} aria-expanded={expanded} onClick={props.onToggle}>
      <Chevron className="size-3.5 shrink-0 text-muted-foreground" />
      <FolderIcon className="size-3.5 shrink-0 text-muted-foreground" />
      <span className="truncate">{group.name}</span>
      {group.isDefault ? <Badge variant="secondary" className="h-4 px-1 text-[10px]">{t('默认')}</Badge> : null}
      <Badge variant="outline" className="ml-auto h-4 px-1 text-[10px]">{macros.length}</Badge>
    </button>
    <div className="flex shrink-0 items-center opacity-100 transition-opacity focus-within:opacity-100 sm:opacity-0 sm:group-hover:opacity-100 sm:group-focus-within:opacity-100">
      <IconAction label={t('在分组中新建宏')} disabled={busy} onClick={() => props.onNewMacro(group.id)}><Plus /></IconAction>
      {!group.isDefault ? <>
        <IconAction label={t('编辑分组 ${}', group.name)} disabled={busy} onClick={() => props.onEditGroup(group)}><Pencil /></IconAction>
        <IconAction label={t('删除分组 ${}', group.name)} disabled={busy} onClick={() => props.onDeleteGroup(group)}><Trash2 /></IconAction>
      </> : null}
    </div>
  </div>
}

interface MacroRowProps {
  macro: MacroItem
  busy: boolean
  onExecute: (macro: MacroExecutionInput) => void
  onEdit: (macro: MacroItem) => void
  onDelete: (macro: MacroItem) => void
}

function MacroRow({ macro, busy, onExecute, onEdit, onDelete }: MacroRowProps) {
  const lines = macroLineCount(macro.command)
  const preview = macroPreview(macro)
  return <div role="treeitem" aria-label={macro.name} draggable={!busy}
    onDragStart={(event) => {
      setDragPayload(event, MACRO_DRAG_TYPE, macro.id)
      event.dataTransfer?.setData('text/plain', macro.filePath || macro.command)
    }}
    className="group flex items-center gap-1 rounded-lg px-1.5 py-1 hover:bg-muted/50">
    <button type="button" disabled={busy} aria-label={t('执行宏 ${}', macro.name)} title={preview}
      className="flex min-w-0 flex-1 items-center gap-1 rounded text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/50"
      onClick={() => onExecute(macro.filePath ? macro : macro.command)}>
      <Play className="size-3 shrink-0 text-muted-foreground" />
      <span className="min-w-0 flex-1">
        <span className="flex items-center gap-1"><span className="truncate text-xs">{macro.name}</span>
          {macro.filePath ? <Badge variant="outline" className="h-4 px-1 text-[10px]">{t('文件')}</Badge> : null}
          {lines > 1 ? <Badge variant="outline" className="h-4 px-1 text-[10px]">{t('${} 行', lines)}</Badge> : null}</span>
        <span className="block truncate font-mono text-[10px] text-muted-foreground">{preview}</span>
      </span>
      {macro.shortcut ? <Badge variant="secondary" className="h-4 flex-shrink-0 px-1 text-[10px]">{macro.shortcut}</Badge> : null}
    </button>
    <div className="flex shrink-0 items-center opacity-100 transition-opacity focus-within:opacity-100 sm:opacity-0 sm:group-hover:opacity-100 sm:group-focus-within:opacity-100">
      <IconAction label={t('编辑宏 ${}', macro.name)} disabled={busy} onClick={() => onEdit(macro)}><Pencil /></IconAction>
      <IconAction label={t('删除 ${}', macro.name)} disabled={busy} onClick={() => onDelete(macro)}><Trash2 /></IconAction>
    </div>
  </div>
}

function IconAction({ label, disabled, onClick, children }: {
  label: string
  disabled: boolean
  onClick: () => void
  children: ReactNode
}) {
  return <Button type="button" size="icon-xs" variant="ghost" aria-label={label} title={label} disabled={disabled} onClick={onClick}>{children}</Button>
}
