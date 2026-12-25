import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { MCPServerCard } from '@/components/settings/MCPServerCard'
import { __clearHandlers, __registerHandler } from '@/test/__mocks__/wails-runtime'

const runtime = vi.hoisted(() => ({
  confirm: vi.fn(async () => true),
  writeText: vi.fn(async () => undefined),
}))

vi.mock('@/lib/confirmDialog', () => ({ requestConfirm: runtime.confirm }))
vi.mock('@/lib/clipboard', () => ({ getClipboard: () => ({ readText: vi.fn(async () => ''), writeText: runtime.writeText }) }))

const service = 'github.com/xuthus5/mssh/internal/service.MCPService'
const getStatusCall = `${service}.GetStatus`
const updateCall = `${service}.UpdateSettings`
const startCall = `${service}.Start`
const stopCall = `${service}.Stop`
const regenerateCall = `${service}.RegenerateToken`

function serverStatus(overrides: Record<string, unknown> = {}) {
  return {
    running: false, url: '', token: 'secret-token', port: 8765, auto_start: false,
    execution_mode: 'read_write', command_timeout_seconds: 60, max_output_bytes: 65536,
    error: '', ...overrides,
  }
}

function registerServer(initial = serverStatus()) {
  let status = initial
  __registerHandler(getStatusCall, async () => status)
  __registerHandler(updateCall, async (input: Record<string, unknown>) => {
    status = serverStatus({ ...input })
    return status
  })
  __registerHandler(startCall, async () => {
    status = serverStatus({ ...status, running: true, url: `http://127.0.0.1:${status.port}/mcp` })
    return status
  })
  __registerHandler(stopCall, async () => { status = serverStatus({ ...status, running: false, url: '' }) })
  __registerHandler(regenerateCall, async () => {
    status = serverStatus({ ...status, token: 'next-token' })
    return status
  })
  return { current: () => status }
}

describe('MCPServerCard', () => {
  beforeEach(() => {
    __clearHandlers()
    runtime.confirm.mockReset()
    runtime.confirm.mockResolvedValue(true)
    runtime.writeText.mockReset()
    runtime.writeText.mockResolvedValue(undefined)
  })

  it('loads independent settings, hides the token, and copies token and client config', async () => {
    registerServer()
    render(<MCPServerCard />)
    expect(await screen.findByText('已停止')).toBeInTheDocument()
    expect(screen.getByLabelText('监听端口')).toHaveValue(8765)
    expect(screen.getByLabelText('访问 Token')).toHaveAttribute('type', 'password')
    expect(screen.getByText(/<MCP_TOKEN>/)).toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: '显示 Token' }))
    expect(screen.getByLabelText('访问 Token')).toHaveAttribute('type', 'text')
    expect(screen.getByText(/Bearer secret-token/)).toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: '复制 Token' }))
    await userEvent.click(screen.getByRole('button', { name: '复制配置' }))
    await waitFor(() => expect(runtime.writeText).toHaveBeenCalledWith('secret-token'))
    expect(runtime.writeText).toHaveBeenLastCalledWith(expect.stringContaining('"Authorization": "Bearer secret-token"'))
  })

  it('saves settings before starting and locks the port while running', async () => {
    const updated = vi.fn(async (input: Record<string, unknown>) => serverStatus({ ...input }))
    __registerHandler(getStatusCall, async () => serverStatus())
    __registerHandler(updateCall, updated)
    __registerHandler(startCall, async () => serverStatus({ running: true, port: 9000, url: 'http://127.0.0.1:9000/mcp' }))
    render(<MCPServerCard />)
    await screen.findByText('已停止')
    fireEvent.change(screen.getByLabelText('监听端口'), { target: { value: '9000' } })
    fireEvent.change(screen.getByLabelText('命令超时（秒）'), { target: { value: '90' } })
    await userEvent.click(screen.getAllByRole('button', { name: '启动' })[0])

    await waitFor(() => expect(updated).toHaveBeenCalledWith(expect.objectContaining({ port: 9000, command_timeout_seconds: 90 })))
    expect(await screen.findAllByText('http://127.0.0.1:9000/mcp')).not.toHaveLength(0)
    expect(screen.getByLabelText('监听端口')).toBeDisabled()
  })

  it('requires confirmation for YOLO mode and surfaces cancellation', async () => {
    const updated = vi.fn(async (input: Record<string, unknown>) => serverStatus({ ...input }))
    __registerHandler(getStatusCall, async () => serverStatus())
    __registerHandler(updateCall, updated)
    runtime.confirm.mockResolvedValueOnce(false)
    render(<MCPServerCard />)
    await screen.findByText('已停止')
    await userEvent.click(screen.getByRole('combobox', { name: '执行模式' }))
    await userEvent.click(await screen.findByRole('option', { name: 'YOLO（全部放行）' }))
    expect(screen.getByText('YOLO 模式已选择')).toBeInTheDocument()
    await userEvent.click(screen.getAllByRole('button', { name: '保存配置' })[0])
    expect(await screen.findByRole('alert')).toHaveTextContent('已取消启用 YOLO 模式')
    expect(updated).not.toHaveBeenCalled()

    await userEvent.click(screen.getAllByRole('button', { name: '保存配置' })[0])
    await waitFor(() => expect(updated).toHaveBeenCalledWith(expect.objectContaining({ execution_mode: 'yolo' })))
    expect(runtime.confirm).toHaveBeenCalledTimes(2)
  })

  it('stops, rotates the token, and shows backend errors', async () => {
    const running = serverStatus({ running: true, url: 'http://127.0.0.1:8765/mcp' })
    registerServer(running)
    const view = render(<MCPServerCard />)
    expect(await screen.findByText('运行中')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '停止' }))
    expect(await screen.findByText('已停止')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '轮换 Token' }))
    await waitFor(() => expect(runtime.writeText).not.toHaveBeenCalled())
    expect(screen.getByLabelText('访问 Token')).toHaveValue('next-token')

    view.unmount()
    __clearHandlers()
    __registerHandler(getStatusCall, async () => serverStatus({ error: 'port busy' }))
    render(<MCPServerCard />)
    expect(await screen.findByText('port busy')).toBeInTheDocument()
  })
})

it('validates fields and handles load failures', async () => {
  __clearHandlers()
  __registerHandler(getStatusCall, async () => { throw new Error('offline') })
  render(<MCPServerCard />)
  expect(await screen.findByRole('alert')).toHaveTextContent('offline')
  __clearHandlers()
  registerServer(serverStatus({ token: '', port: 8765 }))
  const view = render(<MCPServerCard />)
  expect(await view.findAllByText('已停止')).not.toHaveLength(0)
  fireEvent.change(screen.getAllByLabelText('监听端口').at(-1)!, { target: { value: '0' } })
  await userEvent.click(screen.getAllByRole('button', { name: '保存配置' }).at(-1)!)
  expect(await screen.findAllByText('端口需在 1 到 65535 之间')).not.toHaveLength(0)
})
