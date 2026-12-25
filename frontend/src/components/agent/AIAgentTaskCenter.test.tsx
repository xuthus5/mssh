import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { AIAgentTaskCenter } from '@/components/agent/AIAgentTaskCenter'
import { openAIAgentCenter } from '@/lib/aiAgentEvents'
import { __clearHandlers, __emitEvent, __registerHandler } from '@/test/__mocks__/wails-runtime'

const listCall = 'github.com/xuthus5/mssh/internal/service.AIService.ListAgentTasks'
const listApprovalsCall = 'github.com/xuthus5/mssh/internal/service.MCPService.ListPendingApprovals'
const resolveApprovalCall = 'github.com/xuthus5/mssh/internal/service.MCPService.ResolveApproval'

describe('AIAgentTaskCenter', () => {
  beforeEach(() => {
    __clearHandlers()
    __registerHandler(listCall, async () => [])
  })

  it('opens globally and for a selected SSH session', async () => {
    render(<AIAgentTaskCenter />)
    openAIAgentCenter({ sessionID: 9, sessionName: 'prod' })
    expect(await screen.findByText('Agent 任务中心')).toBeInTheDocument()
    expect(screen.getByPlaceholderText('描述要在 prod 上完成的任务')).toBeInTheDocument()
  })

  it('loads and resolves MCP approvals from the unified center', async () => {
    const resolve = vi.fn(async () => undefined)
    let approvals = [{
      id: 'approval-1', source: 'mcp', risk_level: 'l2_high', tool: 'mssh_exec', session_id: 9,
      session_name: 'prod', summary: 'MCP command execution', command_preview: 'uptime', created_at: '', expires_at: '',
    }]
    __registerHandler(listApprovalsCall, async () => approvals)
    __registerHandler(resolveApprovalCall, resolve)
    render(<AIAgentTaskCenter />)
    openAIAgentCenter()
    expect(await screen.findByText('MCP command execution')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '批准' }))
    expect(resolve).toHaveBeenCalledWith('approval-1', true)

    approvals = []
    __emitEvent('execution:approval-resolved', { data: { id: 'approval-1' } })
  })

  it('degrades quietly when MCP approval loading is unavailable', async () => {
    render(<AIAgentTaskCenter />)
    openAIAgentCenter()
    expect(await screen.findByText('暂无 Agent 任务')).toBeInTheDocument()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })
})
