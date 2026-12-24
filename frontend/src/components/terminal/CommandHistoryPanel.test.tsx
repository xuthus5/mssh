import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { CommandHistoryPanel } from '@/components/terminal/CommandHistoryPanel'
import { useToastStore } from '@/components/ui/toast'
import { recordCommand, readCommandHistory } from '@/lib/commandHistory'
import { requestConfirm } from '@/lib/confirmDialog'
import { resetCommandHistoryMutationCoordinator } from '@/lib/commandHistoryMutationCoordinator'
import { resetMacroMutationCoordinator } from '@/lib/macroMutationCoordinator'

const { listHistory, clearHistory, createMacro } = vi.hoisted(() => ({
  listHistory: vi.fn(async (_sessionID: number, _query: string) => [{ id: 1, command: 'git status' }, { id: 2, command: 'npm test' }]),
  clearHistory: vi.fn(async () => {}),
  createMacro: vi.fn(async () => ({ id: 3 })),
}))
vi.mock('@/lib/wails', () => ({
  CommandHistoryService: { List: listHistory, Clear: clearHistory, Add: vi.fn(async () => null) },
  MacroService: { Create: createMacro },
}))
vi.mock('@/lib/confirmDialog', () => ({ requestConfirm: vi.fn(async () => true) }))

describe('CommandHistoryPanel', () => {
  beforeEach(() => {
    localStorage.clear()
    resetCommandHistoryMutationCoordinator()
    resetMacroMutationCoordinator()
    listHistory.mockReset()
    clearHistory.mockReset()
    createMacro.mockReset()
    vi.mocked(requestConfirm).mockReset()
    listHistory.mockResolvedValue([{ id: 1, command: 'git status' }, { id: 2, command: 'npm test' }])
    clearHistory.mockResolvedValue(undefined)
    createMacro.mockResolvedValue({ id: 3 })
    vi.mocked(requestConfirm).mockResolvedValue(true)
    useToastStore.setState({ toasts: [] })
  })

  it('searches and fills a stored command', async () => {
    const onFill = vi.fn()
    render(<CommandHistoryPanel sessionID={1} onClose={vi.fn()} onExecute={vi.fn()} onFill={onFill} />)
    expect(await screen.findByText('git status')).toBeInTheDocument()
    await userEvent.type(screen.getByPlaceholderText('搜索历史命令...'), 'git')
    expect(screen.getByText('git status')).toBeInTheDocument()
    expect(screen.queryByText('npm test')).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '填入终端' }))
    expect(onFill).toHaveBeenCalledWith('git status')
  })

  it('executes a stored command', async () => {
    const onExecute = vi.fn(async () => {})
    render(<CommandHistoryPanel sessionID={1} onClose={vi.fn()} onExecute={onExecute} onFill={vi.fn()} />)

    expect(await screen.findByText('git status')).toBeInTheDocument()
    await userEvent.click(screen.getAllByRole('button', { name: '执行' })[0])

    expect(onExecute).toHaveBeenCalledWith('git status')
  })

  it('surfaces execute failures inline', async () => {
    const onExecute = vi.fn(async () => { throw new Error('terminal disconnected') })
    render(<CommandHistoryPanel sessionID={1} onClose={vi.fn()} onExecute={onExecute} onFill={vi.fn()} />)

    expect(await screen.findByText('git status')).toBeInTheDocument()
    await userEvent.click(screen.getAllByRole('button', { name: '执行' })[0])

    expect(await screen.findByRole('alert')).toHaveTextContent('执行失败: terminal disconnected')
  })

  it('saves a stored command as a macro', async () => {
    render(<CommandHistoryPanel sessionID={1} onClose={vi.fn()} onExecute={vi.fn()} onFill={vi.fn()} />)

    expect(await screen.findByText('git status')).toBeInTheDocument()
    await userEvent.click(screen.getAllByRole('button', { name: '保存为宏' })[0])
    await userEvent.type(screen.getByLabelText('宏名称'), '检查状态')
    await userEvent.click(screen.getByRole('button', { name: '保存宏' }))

    await waitFor(() => expect(createMacro).toHaveBeenCalledWith({
      id: 0,
      name: '检查状态',
      command: 'git status',
      file_path: '',
      shortcut: '',
      group_id: 0,
      delay_ms: 0,
      sort_order: 0,
    }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
  })

  it('keeps macro input available for retry after creation fails', async () => {
    createMacro.mockRejectedValueOnce(new Error('duplicate name'))
    render(<CommandHistoryPanel sessionID={1} onClose={vi.fn()} onExecute={vi.fn()} onFill={vi.fn()} />)

    expect(await screen.findByText('git status')).toBeInTheDocument()
    await userEvent.click(screen.getAllByRole('button', { name: '保存为宏' })[0])
    await userEvent.type(screen.getByLabelText('宏名称'), '检查状态')
    await userEvent.click(screen.getByRole('button', { name: '保存宏' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('创建宏失败: duplicate name')
    expect(screen.getByLabelText('宏名称')).toHaveValue('检查状态')
  })

  it('uses localStorage only for non-positive session buckets', async () => {
    recordCommand(-1, 'echo local')
    render(<CommandHistoryPanel sessionID={-1} onClose={vi.fn()} onExecute={vi.fn()} onFill={vi.fn()} />)
    expect(await screen.findByText('echo local')).toBeInTheDocument()
    expect(listHistory).not.toHaveBeenCalled()
  })

  it('shows remote history list failures inline without toast', async () => {
    listHistory.mockRejectedValueOnce(new Error('history list failed'))
    render(<CommandHistoryPanel sessionID={9} onClose={vi.fn()} onExecute={vi.fn()} onFill={vi.fn()} />)
    expect(await screen.findByRole('alert')).toHaveTextContent('history list failed')
    expect(useToastStore.getState().toasts).toHaveLength(0)
  })

  it('clears remote and local history after confirmation', async () => {
    localStorage.setItem('mssh:command-history:3', JSON.stringify([{ id: 'x', command: 'local leftover', createdAt: 1 }]))
    render(<CommandHistoryPanel sessionID={3} onClose={vi.fn()} onExecute={vi.fn()} onFill={vi.fn()} />)
    expect(await screen.findByText('git status')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '清空历史' }))
    await waitFor(() => expect(requestConfirm).toHaveBeenCalled())
    await waitFor(() => expect(clearHistory).toHaveBeenCalledWith(3))
    expect(readCommandHistory(3)).toEqual([])
    await waitFor(() => expect(useToastStore.getState().toasts.some((item) => item.message.includes('已清空'))).toBe(true))
    expect(screen.queryByText('git status')).not.toBeInTheDocument()
  })

  it('does not clear when confirmation is cancelled', async () => {
    vi.mocked(requestConfirm).mockResolvedValueOnce(false)
    render(<CommandHistoryPanel sessionID={4} onClose={vi.fn()} onExecute={vi.fn()} onFill={vi.fn()} />)
    expect(await screen.findByText('git status')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '清空历史' }))
    await waitFor(() => expect(requestConfirm).toHaveBeenCalled())
    expect(clearHistory).not.toHaveBeenCalled()
    expect(screen.getByText('git status')).toBeInTheDocument()
  })

  it('surfaces remote clear failures inline and keeps history', async () => {
    clearHistory.mockRejectedValueOnce(new Error('clear failed'))
    render(<CommandHistoryPanel sessionID={5} onClose={vi.fn()} onExecute={vi.fn()} onFill={vi.fn()} />)
    expect(await screen.findByText('git status')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '清空历史' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('清空命令历史失败: clear failed')
    expect(screen.getByText('git status')).toBeInTheDocument()
    expect(useToastStore.getState().toasts.filter((item) => item.type === 'error')).toHaveLength(0)
  })

  it('surfaces copy failures panel-owned without toast', async () => {
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText: vi.fn(async () => { throw new Error('clipboard unavailable') }) },
    })
    render(<CommandHistoryPanel sessionID={5} onClose={vi.fn()} onExecute={vi.fn()} onFill={vi.fn()} />)
    expect(await screen.findByText('git status')).toBeInTheDocument()
    await userEvent.click(screen.getAllByRole('button', { name: '复制' })[0])
    expect(await screen.findByRole('alert')).toHaveTextContent('复制失败: clipboard unavailable')
    expect(useToastStore.getState().toasts.filter((item) => item.type === 'error')).toHaveLength(0)
  })

  it('keeps the newest session history when list responses arrive out of order', async () => {
    const pending = new Map<number, (items: Array<{ id: number; command: string }>) => void>()
    listHistory.mockImplementation((sessionID: number) => new Promise((resolve) => { pending.set(sessionID, resolve) }))
    const view = render(<CommandHistoryPanel sessionID={1} onClose={vi.fn()} onExecute={vi.fn()} onFill={vi.fn()} />)
    view.rerender(<CommandHistoryPanel sessionID={2} onClose={vi.fn()} onExecute={vi.fn()} onFill={vi.fn()} />)

    await act(async () => {
      pending.get(2)?.([{ id: 2, command: 'new command' }])
      await Promise.resolve()
    })
    expect(screen.getByText('new command')).toBeInTheDocument()
    await act(async () => {
      pending.get(1)?.([{ id: 1, command: 'old command' }])
      await Promise.resolve()
    })
    expect(screen.getByText('new command')).toBeInTheDocument()
    expect(screen.queryByText('old command')).not.toBeInTheDocument()
  })

  it('does not clear a new session panel when an old clear finishes', async () => {
    let resolveClear: (() => void) | undefined
    listHistory.mockImplementation(async (sessionID: number) => (
      sessionID === 1 ? [{ id: 1, command: 'old command' }] : [{ id: 2, command: 'new command' }]
    ))
    clearHistory.mockImplementationOnce(() => new Promise<void>((resolve) => { resolveClear = resolve }))
    const view = render(<CommandHistoryPanel sessionID={1} onClose={vi.fn()} onExecute={vi.fn()} onFill={vi.fn()} />)
    expect(await screen.findByText('old command')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '清空历史' }))
    await waitFor(() => expect(clearHistory).toHaveBeenCalledWith(1))

    view.rerender(<CommandHistoryPanel sessionID={2} onClose={vi.fn()} onExecute={vi.fn()} onFill={vi.fn()} />)
    expect(await screen.findByText('new command')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '清空历史' })).toBeDisabled()
    await act(async () => {
      resolveClear?.()
      await Promise.resolve()
    })
    expect(screen.getByText('new command')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '清空历史' })).toBeEnabled()
    expect(useToastStore.getState().toasts.some((item) => item.message.includes('已清空'))).toBe(false)
  })

  it('opens only one confirmation for rapid clear clicks', async () => {
    const confirmation = deferred<boolean>()
    vi.mocked(requestConfirm).mockImplementationOnce(() => confirmation.promise)
    render(<CommandHistoryPanel sessionID={6} onClose={vi.fn()} onExecute={vi.fn()} onFill={vi.fn()} />)
    expect(await screen.findByText('git status')).toBeInTheDocument()
    const clear = screen.getByRole('button', { name: '清空历史' })
    act(() => {
      fireEvent.click(clear)
      fireEvent.click(clear)
    })
    expect(requestConfirm).toHaveBeenCalledOnce()
    await act(async () => confirmation.resolve(false))
  })

  it('shares clear state and refreshes history across split panes', async () => {
    const clearing = deferred<void>()
    let cleared = false
    listHistory.mockImplementation(async () => cleared ? [] : [{ id: 1, command: 'git status' }])
    clearHistory.mockImplementation(async () => {
      await clearing.promise
      cleared = true
    })
    render(<>
      <section data-testid="first-history"><CommandHistoryPanel sessionID={7} onClose={vi.fn()} onExecute={vi.fn()} onFill={vi.fn()} /></section>
      <section data-testid="second-history"><CommandHistoryPanel sessionID={7} onClose={vi.fn()} onExecute={vi.fn()} onFill={vi.fn()} /></section>
    </>)
    const first = within(screen.getByTestId('first-history'))
    const second = within(screen.getByTestId('second-history'))
    expect(await first.findByText('git status')).toBeInTheDocument()
    expect(await second.findByText('git status')).toBeInTheDocument()

    await userEvent.click(first.getByRole('button', { name: '清空历史' }))
    await waitFor(() => expect(clearHistory).toHaveBeenCalledOnce())

    expect(second.getByRole('button', { name: '清空历史' })).toBeDisabled()
    expect(second.getByRole('button', { name: '关闭历史' })).toBeEnabled()
    await act(async () => { clearing.resolve(); await clearing.promise })
    await waitFor(() => expect(first.queryByText('git status')).not.toBeInTheDocument())
    await waitFor(() => expect(second.queryByText('git status')).not.toBeInTheDocument())
  })
})

function deferred<T>() {
  let resolve!: (value: T) => void
  const promise = new Promise<T>((resolvePromise) => { resolve = resolvePromise })
  return { promise, resolve }
}
