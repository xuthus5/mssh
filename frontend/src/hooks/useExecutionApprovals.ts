import { useCallback, useEffect, useState } from 'react'
import { Events } from '@wailsio/runtime'
import { MCPService } from '@/lib/wails'
import type { ExecutionApprovalRequest } from '../../bindings/github.com/xuthus5/mssh/internal/model/models'

const APPROVAL_REQUESTED_EVENT = 'execution:approval-requested'
const APPROVAL_RESOLVED_EVENT = 'execution:approval-resolved'

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error)
}

export function useExecutionApprovals(enabled: boolean) {
  const [approvals, setApprovals] = useState<ExecutionApprovalRequest[]>([])
  const [pending, setPending] = useState<string | null>(null)
  const [error, setError] = useState('')

  const reload = useCallback(async () => {
    if (!enabled) return
    try {
      const next = await MCPService.ListPendingApprovals()
      setApprovals(next ?? [])
      setError('')
    } catch {
      setApprovals([])
    }
  }, [enabled])

  useEffect(() => { void reload() }, [reload])
  useEffect(() => enabled ? Events.On(APPROVAL_REQUESTED_EVENT, () => { void reload() }) : undefined, [enabled, reload])
  useEffect(() => enabled ? Events.On(APPROVAL_RESOLVED_EVENT, () => { void reload() }) : undefined, [enabled, reload])

  const resolve = useCallback(async (id: string, approved: boolean) => {
    setPending(id)
    setError('')
    try {
      await MCPService.ResolveApproval(id, approved)
      setApprovals((current) => current.filter((item) => item.id !== id))
    } catch (resolveError) {
      setError(errorMessage(resolveError))
    } finally {
      setPending(null)
    }
  }, [])

  return { approvals, pending, error, reload, resolve }
}
