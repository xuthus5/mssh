import { useCallback, useEffect, useState } from 'react'
import { toast } from '@/components/ui/toast'
import { getClipboard } from '@/lib/clipboard'
import { MCPService } from '@/lib/wails'
import { requestConfirm } from '@/lib/confirmDialog'
import { t } from '@/i18n'
import {
  MCPExecutionMode,
  MCPServerInput,
  type MCPServerStatus,
} from '../../../bindings/github.com/xuthus5/mssh/internal/model/models'

export interface MCPServerDraft {
  port: string
  autoStart: boolean
  executionMode: MCPExecutionMode
  commandTimeoutSeconds: string
  maxOutputBytes: string
}

const defaultDraft: MCPServerDraft = {
  port: '8765',
  autoStart: false,
  executionMode: MCPExecutionMode.MCPExecutionReadWrite,
  commandTimeoutSeconds: '60',
  maxOutputBytes: '65536',
}

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error)
}

function draftFromStatus(status: MCPServerStatus): MCPServerDraft {
  return {
    port: String(status.port || 8765),
    autoStart: status.auto_start,
    executionMode: status.execution_mode || MCPExecutionMode.MCPExecutionReadWrite,
    commandTimeoutSeconds: String(status.command_timeout_seconds || 60),
    maxOutputBytes: String(status.max_output_bytes || 65536),
  }
}

function parseDraft(draft: MCPServerDraft): MCPServerInput {
  const port = Number(draft.port)
  const timeout = Number(draft.commandTimeoutSeconds)
  const maxOutput = Number(draft.maxOutputBytes)
  if (!Number.isInteger(port) || port < 1 || port > 65535) {
    throw new Error(t('端口需在 1 到 65535 之间'))
  }
  if (!Number.isInteger(timeout) || timeout < 1 || timeout > 300) {
    throw new Error(t('命令超时需在 1 到 300 秒之间'))
  }
  if (!Number.isInteger(maxOutput) || maxOutput < 1024 || maxOutput > 4194304) {
    throw new Error(t('最大输出需在 1024 到 4194304 字节之间'))
  }
  return new MCPServerInput({
    port,
    auto_start: draft.autoStart,
    execution_mode: draft.executionMode,
    command_timeout_seconds: timeout,
    max_output_bytes: maxOutput,
  })
}

export function useMCPServerController() {
  const state = useMCPServerState()
  return { ...state, updateDraft: state.setDraft }
}

function useMCPServerState() {
  const [status, setStatus] = useState<MCPServerStatus | null>(null)
  const [draft, setDraft] = useState<MCPServerDraft>(defaultDraft)
  const [pending, setPending] = useState<string | null>(null)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  const applyStatus = useCallback((next: MCPServerStatus) => {
    setStatus(next)
    setDraft(draftFromStatus(next))
  }, [])
  useMCPServerLoad(applyStatus, setError, setLoading)
  const setDraftValue = useCallback((changes: Partial<MCPServerDraft>) => {
    setDraft((current) => ({ ...current, ...changes }))
  }, [])
  const run = useCallback(async (name: string, action: () => Promise<void>) => {
    setPending(name)
    setError('')
    try {
      await action()
    } catch (actionError) {
      setError(errorMessage(actionError))
    } finally {
      setPending(null)
    }
  }, [])
  const persist = useCallback(async () => {
    const input = parseDraft(draft)
    if (draft.executionMode === MCPExecutionMode.MCPExecutionYolo) {
      const confirmed = await requestConfirm({
        title: t('启用 YOLO 执行模式？'),
        description: t('该模式会跳过所有命令审批并允许直接执行，包括高风险命令。请仅在你完全信任调用方时使用。'),
        confirmLabel: t('确认启用'), cancelLabel: t('取消'), destructive: true,
      })
      if (!confirmed) throw new Error(t('已取消启用 YOLO 模式'))
    }
    applyStatus(await MCPService.UpdateSettings(input))
  }, [applyStatus, draft])
  return { status, draft, setDraft: setDraftValue, pending, error, loading, applyStatus, run, persist, setError }
}

function useMCPServerLoad(applyStatus: (next: MCPServerStatus) => void, setError: (value: string) => void, setLoading: (value: boolean) => void) {
  useEffect(() => {
    let active = true
    void (async () => {
      try {
        const next = await MCPService.GetStatus()
        if (active) applyStatus(next)
      } catch (loadError) {
        if (active) setError(errorMessage(loadError))
      } finally {
        if (active) setLoading(false)
      }
    })()
    return () => { active = false }
  }, [applyStatus, setError, setLoading])
}

export function useMCPServerActions(controller: ReturnType<typeof useMCPServerController>) {
  const { run, persist, applyStatus } = controller
  const save = useCallback(() => run('save', persist), [persist, run])
  const start = useCallback(() => run('start', async () => {
    await persist()
    applyStatus(await MCPService.Start())
  }), [applyStatus, persist, run])
  const stop = useCallback(() => run('stop', async () => {
    await MCPService.Stop()
    applyStatus(await MCPService.GetStatus())
  }), [applyStatus, run])
  const regenerate = useCallback(() => run('regenerate', async () => {
    applyStatus(await MCPService.RegenerateToken())
    toast(t('MCP Token 已轮换'), 'success')
  }), [applyStatus, run])
  const copy = useCallback((name: string, value: () => string, message: string) => {
    void run(name, async () => {
      const text = value()
      if (!text) return
      await getClipboard().writeText(text)
      toast(message, 'success')
    })
  }, [run])
  return { save, start, stop, regenerate, copy }
}

export function buildMCPClientConfig(status: MCPServerStatus | null, draft: MCPServerDraft, revealToken: boolean): string {
  const port = status?.running && status.port > 0 ? status.port : Number(draft.port) || 8765
  const url = status?.url || `http://127.0.0.1:${port}/mcp`
  const token = status?.token ? (revealToken ? status.token : '<MCP_TOKEN>') : '<MCP_TOKEN>'
  return JSON.stringify({
    mcpServers: {
      mssh: {
        url,
        headers: { Authorization: `Bearer ${token}` },
      },
    },
  }, null, 2)
}
