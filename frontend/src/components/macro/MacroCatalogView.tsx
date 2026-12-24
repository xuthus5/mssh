import { useMemo, useState, type DragEvent } from 'react'
import { FolderPlus, Plus, RefreshCw } from 'lucide-react'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { MacroGroupSection } from '@/components/macro/MacroGroupSection'
import { t } from '@/i18n'
import { MACRO_DRAG_TYPE, isDragPayload, readDragPayload } from '@/lib/dragDrop'
import type { MacroExecutionInput } from '@/lib/executeMacro'
import { groupMacroSections, type MacroGroupItem, type MacroItem } from '@/lib/macroCatalog'

export interface MacroCatalogActions {
  onExecute: (macro: MacroExecutionInput) => void
  onNewMacro: (groupId?: string) => void
  onNewGroup: () => void
  onEditMacro: (macro: MacroItem) => void
  onDeleteMacro: (macro: MacroItem) => void
  onEditGroup: (group: MacroGroupItem) => void
  onDeleteGroup: (group: MacroGroupItem) => void
  onMoveMacro?: (macroId: string, groupId: string) => void | Promise<void>
}

interface Props extends MacroCatalogActions {
  title: string
  groups: MacroGroupItem[]
  macros: MacroItem[]
  loading: boolean
  busy: boolean
  error: string
  actionError: string
  showRefresh?: boolean
  onRefresh: () => void
}

export function MacroCatalogView(props: Props) {
  const [expanded, setExpanded] = useState<Set<string> | null>(null)
  const [dragTarget, setDragTarget] = useState<string | null>(null)
  const sections = useMemo(() => groupMacroSections(props.groups, props.macros), [props.groups, props.macros])
  const initialExpanded = useMemo(() => new Set(props.groups.filter((group) => group.isDefault).map((group) => group.id)), [props.groups])
  const visibleExpanded = expanded ?? initialExpanded
  const toggle = (id: string) => setExpanded((current) => {
    const next = new Set(current ?? initialExpanded)
    if (next.has(id)) next.delete(id)
    else next.add(id)
    return next
  })
  const moveToGroup = (groupId: string) => (event: DragEvent<HTMLDivElement>) => {
    if (props.busy || !isDragPayload(event, MACRO_DRAG_TYPE)) return
    event.preventDefault()
    event.stopPropagation()
    setDragTarget(null)
    const macroID = readDragPayload(event, MACRO_DRAG_TYPE)
    if (macroID) void Promise.resolve(props.onMoveMacro?.(macroID, groupId)).catch(() => undefined)
  }
  const leaveGroup = (groupId: string) => (event: DragEvent<HTMLDivElement>) => {
    if (event.relatedTarget instanceof Node && event.currentTarget.contains(event.relatedTarget)) return
    setDragTarget((current) => current === groupId ? null : current)
  }
  return <section className="flex min-h-0 flex-1 flex-col" aria-label={t('宏目录')}>
    <CatalogHeader {...props} />
    {props.error ? <Alert variant="destructive" className="mx-2 mb-2"><AlertDescription className="flex items-center justify-between gap-2 text-xs">
      <span>{t('宏加载失败: ${}', props.error)}</span><Button size="xs" variant="outline" disabled={props.busy} onClick={props.onRefresh}>{t('重试')}</Button>
    </AlertDescription></Alert> : null}
    {props.actionError ? <p role="alert" className="mx-2 mb-2 rounded-lg border border-destructive/30 bg-destructive/10 p-2 text-xs text-destructive">{props.actionError}</p> : null}
    <div role="tree" aria-label={t('宏分组目录')} className="min-h-0 flex-1 overflow-y-auto px-1 pb-2">
      {props.loading && sections.length === 0 ? <p className="px-2 py-3 text-xs text-muted-foreground">{t('加载宏...')}</p>
        : sections.map(({ group, macros }) => <MacroGroupSection key={group.id} group={group} macros={macros}
          expanded={visibleExpanded.has(group.id)} busy={props.busy} onToggle={() => toggle(group.id)}
          onExecute={props.onExecute} onNewMacro={(id) => props.onNewMacro(id)} onEditMacro={props.onEditMacro}
          onDeleteMacro={props.onDeleteMacro} onEditGroup={props.onEditGroup} onDeleteGroup={props.onDeleteGroup}
          dragOver={dragTarget === group.id} onDragOver={(event) => {
            if (props.busy || !isDragPayload(event, MACRO_DRAG_TYPE)) return
            event.preventDefault()
            setDragTarget(group.id)
          }} onDragLeave={leaveGroup(group.id)}
          onDrop={moveToGroup(group.id)} />)}
    </div>
  </section>
}

function CatalogHeader(props: Props) {
  return <div className="mb-2 flex items-center gap-1 px-2 pt-1">
    <span className="min-w-0 flex-1 truncate text-xs font-medium text-muted-foreground">{props.title}</span>
    {props.showRefresh ? <Button type="button" size="icon-xs" variant="ghost" aria-label={t('刷新宏目录')} title={t('刷新宏目录')} disabled={props.busy || props.loading} onClick={props.onRefresh}><RefreshCw /></Button> : null}
    <Button type="button" size="icon-xs" variant="ghost" aria-label={t('新建宏分组')} title={t('新建宏分组')} disabled={props.busy} onClick={props.onNewGroup}><FolderPlus /></Button>
    <Button type="button" size="icon-xs" variant="ghost" aria-label={t('添加宏')} title={t('添加宏')} disabled={props.busy} onClick={() => props.onNewMacro()}><Plus /></Button>
  </div>
}
