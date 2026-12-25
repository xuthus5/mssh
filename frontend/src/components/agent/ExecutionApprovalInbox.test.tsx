import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { ExecutionApprovalInbox } from '@/components/agent/ExecutionApprovalInbox'
import { ExecutionRiskLevel, type ExecutionApprovalRequest } from '../../../bindings/github.com/xuthus5/mssh/internal/model/models'

function approval(overrides: Partial<ExecutionApprovalRequest> = {}) {
  return {
    id: 'approval-1', source: 'mcp', risk_level: ExecutionRiskLevel.ExecutionRiskHigh, tool: 'mssh_exec', session_id: 9,
    session_name: 'prod', summary: 'MCP command execution', command_preview: 'rm -rf /tmp/demo',
    operation_digest: 'digest', created_at: '', expires_at: '', ...overrides,
  } as ExecutionApprovalRequest
}

describe('ExecutionApprovalInbox', () => {
  it('renders MCP and AI approvals with risk and source labels', async () => {
    const onResolve = vi.fn(async () => undefined)
    render(<ExecutionApprovalInbox approvals={[approval(), approval({ id: 'ai:1:2', source: 'ai_agent', risk_level: ExecutionRiskLevel.ExecutionRiskWrite, tool: 'ssh.write_file', command_preview: '' })]} pending={null} onResolve={onResolve} />)
    expect(screen.getByText('有 2 个外部执行请求等待审批')).toBeInTheDocument()
    expect(screen.getByText('L2 高风险')).toBeInTheDocument()
    expect(screen.getByText('L1 写入')).toBeInTheDocument()
    expect(screen.getByText('MCP')).toBeInTheDocument()
    expect(screen.getByText('AI Agent')).toBeInTheDocument()
    await userEvent.click(screen.getAllByRole('button', { name: '批准' })[0])
    await userEvent.click(screen.getAllByRole('button', { name: '拒绝' })[0])
    expect(onResolve).toHaveBeenCalledWith('approval-1', true)
    expect(onResolve).toHaveBeenCalledWith('approval-1', false)
  })

  it('uses a strong warning and distinct action for L3 approvals', async () => {
    const onResolve = vi.fn(async () => undefined)
    render(<ExecutionApprovalInbox approvals={[approval({ risk_level: ExecutionRiskLevel.ExecutionRiskCritical })]} pending={null} onResolve={onResolve} />)
    expect(screen.getByText('L3 极高风险')).toBeInTheDocument()
    expect(screen.getByText('L3 为最高风险，请确认命令来源与影响后再批准。')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '确认高危并批准' }))
    expect(onResolve).toHaveBeenCalledWith('approval-1', true)
  })

  it('shows errors and disables actions while resolving', () => {
    render(<ExecutionApprovalInbox approvals={[approval()]} pending="approval-1" error="resolve failed" onResolve={vi.fn(async () => undefined)} />)
    expect(screen.getByRole('alert')).toHaveTextContent('resolve failed')
    expect(screen.getByRole('button', { name: '批准' })).toBeDisabled()
    expect(screen.getByRole('button', { name: '拒绝' })).toBeDisabled()
  })
})

it('handles all risk labels and default sources', () => {
  render(<ExecutionApprovalInbox approvals={[
    approval({ id: 'a', risk_level: ExecutionRiskLevel.ExecutionRiskReadOnly, source: 'other', summary: '' }),
    approval({ id: 'b', risk_level: ExecutionRiskLevel.ExecutionRiskWrite }),
    approval({ id: 'c', risk_level: 'unknown' as never }),
  ]} pending={null} onResolve={vi.fn(async () => undefined)} />)
  expect(screen.getByText('L0 只读')).toBeInTheDocument()
  expect(screen.getByText('L1 写入')).toBeInTheDocument()
  expect(screen.getByText('unknown')).toBeInTheDocument()
  expect(screen.getByText('请求执行命令')).toBeInTheDocument()
})
