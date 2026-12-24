import { useCallback, useEffect, useLayoutEffect, useRef, useState, type KeyboardEvent, type RefObject } from 'react'
import { ClipboardPaste, PenLine, Play, RotateCw, X } from 'lucide-react'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Field, FieldLabel } from '@/components/ui/field'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { Textarea } from '@/components/ui/textarea'
import { recordCommand } from '@/lib/commandHistory'
import { MacroService, TerminalService } from '@/lib/wails'
import { useAppStore } from '@/store/appStore'
import { t } from '@/i18n'


interface Props { open: boolean; terminalID: string; sessionID: number; onClose: () => void }
interface MacroItem { id: number; name: string; command: string; file_path?: string; shortcut: string }
type MacroState =
  | { status: 'idle' | 'loading' | 'ready'; items: MacroItem[]; error: '' }
  | { status: 'error'; items: MacroItem[]; error: string }

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error)
}

function commandWithEnter(command: string): string {
  return /[\r\n]$/.test(command) ? command : `${command}\r`
}

async function executeTerminalMacro(terminalID: string, macro: MacroItem) {
  if (macro.file_path) return MacroService.ExecuteByID(terminalID, macro.id)
  return MacroService.Execute(terminalID, macro.command)
}

function useMacroCatalog(open: boolean) {
  const requestRef = useRef(0)
  const wasOpenRef = useRef(false)
  const [state, setState] = useState<MacroState>({ status: 'idle', items: [], error: '' })
  const load = useCallback(async () => {
    const requestID = ++requestRef.current
    setState({ status: 'loading', items: [], error: '' })
    try {
      const items = await MacroService.List()
      if (requestID === requestRef.current) setState({ status: 'ready', items: items ?? [], error: '' })
    } catch (error: unknown) {
      if (requestID === requestRef.current) {
        const message = errorMessage(error)
        setState({ status: 'error', items: [], error: message })
      }
    }
  }, [])
  useEffect(() => {
    const opening = open && !wasOpenRef.current
    wasOpenRef.current = open
    if (opening) void load()
  }, [load, open])
  useEffect(() => () => { requestRef.current += 1 }, [])
  return { load, state }
}

function useAsyncGate(identity: string) {
  const activeRef = useRef(false)
  const mountedRef = useRef(true)
  const targetGeneration = useRef(0)
  const actionID = useRef(0)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  useLayoutEffect(() => {
    targetGeneration.current += 1
    setError('')
  }, [identity])
  useLayoutEffect(() => {
    mountedRef.current = true
    return () => {
      mountedRef.current = false
      targetGeneration.current += 1
      actionID.current += 1
    }
  }, [])
  const run = useCallback(async (action: () => Promise<void>, errorPrefix: string) => {
    if (activeRef.current) return false
    const generation = targetGeneration.current
    const request = ++actionID.current
    const isCurrent = () => mountedRef.current && targetGeneration.current === generation && actionID.current === request
    activeRef.current = true
    setBusy(true)
    setError('')
    try {
      await action()
      return isCurrent()
    } catch (actionError: unknown) {
      if (isCurrent()) setError(t('${}: ${}', errorPrefix, errorMessage(actionError)))
      return false
    } finally {
      const ownsLease = actionID.current === request
      if (ownsLease) activeRef.current = false
      if (ownsLease && mountedRef.current) setBusy(false)
    }
  }, [])
  return { busy, error, setError, run }
}

function MacroList({ state, busy, onExecute, onRetry }: {
  state: MacroState; busy: boolean; onExecute: (macro: MacroItem) => void; onRetry: () => void
}) {
  if (state.status === 'idle' || state.status === 'loading') {
    return <div aria-label={t('宏加载中')} className="flex flex-1 gap-2"><Skeleton className="h-6 w-20" /><Skeleton className="h-6 w-24" /></div>
  }
  if (state.status === 'error') {
    return <Alert variant="destructive" className="flex-1 py-1.5"><AlertDescription className="flex items-center justify-between gap-2 text-xs">
      <span>{t('宏加载失败:')} {state.error}</span><Button size="xs" variant="outline" onClick={onRetry}><RotateCw data-icon="inline-start" />{t('重试')}</Button>
    </AlertDescription></Alert>
  }
  if (state.items.length === 0) return <span className="text-xs text-muted-foreground">{t('暂无可用宏')}</span>
  return <div className="flex max-h-16 flex-1 flex-wrap gap-1.5 overflow-y-auto pr-1">
    {state.items.map((macro) => <Button key={macro.id} type="button" size="xs" variant="secondary" disabled={busy}
      aria-label={t('执行宏 ${}', macro.name)} title={macro.file_path || macro.command} onClick={() => onExecute(macro)}>
      {macro.name}{macro.file_path && <Badge variant="outline" className="h-4 px-1 text-[10px]">{t('文件')}</Badge>}{macro.shortcut && <Badge variant="outline" className="h-4 px-1 text-[10px]">{macro.shortcut}</Badge>}
    </Button>)}
  </div>
}

interface PanelViewProps {
  busy: boolean; content: string; actionError: string; inputRef: RefObject<HTMLTextAreaElement | null>; macros: MacroState
  onChange: (value: string) => void; onClose: () => void; onExecute: () => void
  onExecuteMacro: (macro: MacroItem) => void; onKeyDown: (event: KeyboardEvent<HTMLTextAreaElement>) => void
  onPaste: () => void; onRetry: () => void
}

function ComposePanelView(props: PanelViewProps) {
  const hasContent = props.content.trim().length > 0
  return <section aria-label={t('终端撰写面板')} className="mx-2 mb-2 flex max-h-72 flex-shrink-0 flex-col gap-3 rounded-xl border border-border bg-background p-3 shadow-sm">
    <header className="flex items-start justify-between gap-3">
      <div className="flex min-w-0 items-center gap-2"><PenLine className="size-4 text-primary" />
        <div><h2 className="text-sm font-medium">{t('撰写终端内容')}</h2><p className="text-xs text-muted-foreground">{t('组织多行命令，执行或仅粘贴到当前终端')}</p></div>
      </div>
      <Button type="button" size="icon-xs" variant="ghost" aria-label={t('关闭撰写面板')}
        disabled={props.busy} onClick={props.onClose}><X /></Button>
    </header>
    {props.actionError ? <Alert variant="destructive"><AlertDescription>{props.actionError}</AlertDescription></Alert> : null}
    <div className="flex min-h-6 items-start gap-2"><span className="pt-1 text-xs font-medium text-muted-foreground">{t('宏')}</span>
      <MacroList state={props.macros} busy={props.busy} onExecute={props.onExecuteMacro} onRetry={props.onRetry} />
    </div>
    <Field>
      <FieldLabel htmlFor="terminal-compose-input" className="sr-only">{t('撰写终端内容')}</FieldLabel>
      <Textarea id="terminal-compose-input" ref={props.inputRef} autoFocus value={props.content} disabled={props.busy}
        aria-label={t('撰写终端内容')} placeholder={t('输入要发送到终端的内容…')} className="min-h-20 max-h-36 resize-y font-mono text-sm"
        onChange={(event) => props.onChange(event.target.value)} onKeyDown={props.onKeyDown} />
      <div className="flex items-center justify-between gap-3">
        <span className="text-xs text-muted-foreground">{t('Ctrl/⌘ + Enter 执行')}</span>
        <div className="flex items-center gap-2">
          <Button type="button" size="sm" variant="outline" disabled={!hasContent || props.busy} onClick={props.onPaste}><ClipboardPaste data-icon="inline-start" />{t('粘贴')}</Button>
          <Button type="button" size="sm" disabled={!hasContent || props.busy} onClick={props.onExecute}>
            {props.busy ? <Spinner data-icon="inline-start" /> : <Play data-icon="inline-start" />}{t('执行')}
          </Button>
        </div>
      </div>
    </Field>
  </section>
}

export function TerminalComposePanel({ open, terminalID, sessionID, onClose }: Props) {
  const inputRef = useRef<HTMLTextAreaElement>(null)
  const focusTimer = useRef<number | null>(null)
  const [content, setContent] = useState('')
  const macros = useMacroCatalog(open)
  const { busy, error, setError, run } = useAsyncGate(`${sessionID}:${terminalID}`)
  useEffect(() => () => {
    if (focusTimer.current !== null) window.clearTimeout(focusTimer.current)
  }, [sessionID, terminalID, open])
  const execute = useCallback(async () => {
    if (!content.trim()) return
    const command = content
    const succeeded = await run(async () => { await TerminalService.Write(terminalID, commandWithEnter(command)) }, t('执行失败'))
    if (!succeeded) return
    recordCommand(sessionID, command)
    setContent('')
    focusTimer.current = window.setTimeout(() => inputRef.current?.focus(), 0)
  }, [content, run, sessionID, terminalID])
  const paste = useCallback(() => {
    const terminal = useAppStore.getState().terminalPool.get(terminalID)?.terminal
    if (!terminal) {
      setError(t('当前终端不可用'))
      return
    }
    setError('')
    terminal.paste(content)
    terminal.focus()
  }, [content, setError, terminalID])
  const executeMacro = useCallback(async (macro: MacroItem) => {
    const succeeded = await run(async () => { await executeTerminalMacro(terminalID, macro) }, t('宏执行失败'))
    if (!succeeded) return
    if (!macro.file_path) recordCommand(sessionID, macro.command)
    useAppStore.getState().terminalPool.get(terminalID)?.terminal.focus()
  }, [run, sessionID, terminalID])
  const onKeyDown = (event: KeyboardEvent<HTMLTextAreaElement>) => {
    event.stopPropagation()
    if (!(event.ctrlKey || event.metaKey) || event.key !== 'Enter') return
    event.preventDefault()
    void execute()
  }
  const close = useCallback(() => {
    if (!busy) onClose()
  }, [busy, onClose])
  if (!open) return null
  return <ComposePanelView busy={busy} content={content} actionError={error} inputRef={inputRef} macros={macros.state}
    onChange={setContent} onClose={close} onExecute={() => { void execute() }} onExecuteMacro={(macro) => { void executeMacro(macro) }}
    onKeyDown={onKeyDown} onPaste={paste} onRetry={() => { void macros.load() }} />
}
