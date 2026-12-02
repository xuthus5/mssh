import { describe, it, expect, vi, beforeEach } from 'vitest'
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import SessionDialog from '@/components/session/SessionDialog'
import { useToastStore } from '@/components/ui/toast'
import type { AssetColorToken } from '@/lib/sessionModels'

const listKeys = vi.fn(async (): Promise<Array<{ id: number; name: string; type: string }>> => [])
vi.mock('@/lib/wails', () => ({ KeyService: { List: () => listKeys() }, SessionService: { TestSSHJumpHost: vi.fn() } }))

describe('SessionDialog', () => {
  const defaultProps = {
    open: true,
    onOpenChange: vi.fn(),
    session: undefined as undefined | null,
    onSave: vi.fn(),
    environments: [],
    projects: [],
    assetTags: [],
    onCreateEnvironment: vi.fn(async (name: string, colorToken: AssetColorToken) => ({ id: 'environment-1', name, colorToken, sortOrder: 0, sessionCount: 0 })),
    onCreateProject: vi.fn(async (name: string, code: string) => ({ id: 'project-1', name, code, description: '', sortOrder: 0, sessionCount: 0 })),
    onCreateTag: vi.fn(async (name: string, colorToken: AssetColorToken) => ({ id: 'tag-1', name, colorToken, sessionCount: 0 })),
  }

  beforeEach(() => {
    defaultProps.onOpenChange = vi.fn()
    defaultProps.onSave = vi.fn()
    defaultProps.session = undefined
    listKeys.mockReset()
    listKeys.mockResolvedValue([])
    useToastStore.setState({ toasts: [] })
  })

  it('renders all form fields', () => {
    render(<SessionDialog {...defaultProps} />)
    expect(screen.getByText('新建会话')).toBeInTheDocument()
    expect(screen.getByText('名称')).toBeInTheDocument()
    expect(screen.getByText('主机')).toBeInTheDocument()
    expect(screen.getByText('端口')).toBeInTheDocument()
    expect(screen.getByText('用户名')).toBeInTheDocument()
    expect(screen.getByText('认证方式')).toBeInTheDocument()
  })

  it('groups credentials before asset metadata', () => {
    render(<SessionDialog {...defaultProps} />)

    expect(screen.getByRole('dialog')).toHaveClass('max-h-[calc(100vh-2rem)]', 'overflow-y-auto', 'sm:max-w-lg')
    expect(screen.getByText('连接与认证')).toBeInTheDocument()
    expect(screen.getByText('资产归属')).toBeInTheDocument()
    expect(screen.getByText('终端选项')).toBeInTheDocument()

    const username = screen.getByLabelText('用户名')
    const password = screen.getByLabelText('密码')
    const environment = screen.getByLabelText('环境')
    expect(username.compareDocumentPosition(password) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(password.compareDocumentPosition(environment) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  })

  it('collapses terminal options by default', async () => {
    const user = userEvent.setup()
    render(<SessionDialog {...defaultProps} />)

    const terminalToggle = screen.getByRole('button', { name: '终端选项' })
    expect(terminalToggle).toHaveAttribute('aria-expanded', 'false')
    expect(screen.queryByLabelText('登录后执行命令')).not.toBeInTheDocument()

    await user.click(terminalToggle)
    expect(terminalToggle).toHaveAttribute('aria-expanded', 'true')
    expect(screen.getByLabelText('登录后执行命令')).toBeInTheDocument()

    await user.click(terminalToggle)
    expect(terminalToggle).toHaveAttribute('aria-expanded', 'false')
    expect(screen.queryByLabelText('登录后执行命令')).not.toBeInTheDocument()
  })

  it('shows password field by default (auth=password)', () => {
    render(<SessionDialog {...defaultProps} />)
    expect(screen.getAllByText('密码').length).toBeGreaterThan(0)
  })

  it('shows key ID field when switching to key auth', async () => {
    const user = userEvent.setup()
    render(<SessionDialog {...defaultProps} />)

    const comboboxes = screen.getAllByRole('combobox')
    await user.click(comboboxes[0])
    await user.click(await screen.findByRole('option', { name: '密钥' }))

    expect(screen.getByText('SSH 密钥')).toBeInTheDocument()
  })

  it('fills form with existing session data when editing', () => {
    render(<SessionDialog {...defaultProps} session={{
      id: '1', name: 'prod-db', host: 'db.prod.com', port: 3306,
      username: 'admin', authMethod: 'password', keepAlive: 60,
      termType: 'xterm-256color', folderId: null,
    }} />)
    expect(screen.getByText('编辑会话')).toBeInTheDocument()
    expect(screen.getByDisplayValue('prod-db')).toBeInTheDocument()
    expect(screen.getByDisplayValue('db.prod.com')).toBeInTheDocument()
    expect(screen.getByDisplayValue('3306')).toBeInTheDocument()
    expect(screen.getByDisplayValue('admin')).toBeInTheDocument()
  })

  it('calls onSave with form data when submitted', async () => {
    const user = userEvent.setup()
    render(<SessionDialog {...defaultProps} />)

    const inputs = screen.getAllByRole('textbox')
    // textbox roles: name(0), host(1), username(2), termType(3)
    await user.clear(inputs[0])
    await user.type(inputs[0], 'test')
    await user.clear(inputs[1])
    await user.type(inputs[1], '10.0.0.1')
    await user.clear(inputs[2])
    await user.type(inputs[2], 'root')

    await user.click(screen.getByRole('button', { name: '创建会话' }))

    expect(defaultProps.onSave).toHaveBeenCalledWith(
      expect.objectContaining({
        name: 'test', host: '10.0.0.1', username: 'root', keepAlive: 0,
      }),
    )
  })

  it('preserves asset input and displays the save error', async () => {
    const user = userEvent.setup()
    defaultProps.onSave.mockRejectedValueOnce(new Error('保存失败'))
    render(<SessionDialog {...defaultProps} environments={[{ id: 'env', name: '生产', colorToken: 'red', sortOrder: 0, sessionCount: 0 }]} />)
    const inputs = screen.getAllByRole('textbox')
    await user.type(inputs[0], 'server')
    await user.type(inputs[1], '127.0.0.1')
    await user.type(inputs[2], 'root')
    await user.type(screen.getByLabelText('备注'), '不要丢失')
    await user.click(screen.getByRole('button', { name: '创建会话' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('创建会话失败: 保存失败')
    expect(useToastStore.getState().toasts.some((item) => item.message.includes('保存失败'))).toBe(false)
    expect(screen.getByLabelText('备注')).toHaveValue('不要丢失')
    expect(screen.getByRole('dialog')).toBeInTheDocument()
  })

  it('uses the global keep-alive default for new sessions', async () => {
    const user = userEvent.setup()
    render(<SessionDialog {...defaultProps} />)

    await user.click(screen.getByRole('button', { name: '终端选项' }))
    await waitFor(() => expect(screen.getByRole('spinbutton', { name: '保活间隔 (秒，0 使用全局默认)' })).toHaveValue(0))
  })

  it('explains the keep-alive limitation', async () => {
    const user = userEvent.setup()
    render(<SessionDialog {...defaultProps} />)

    await user.click(screen.getByRole('button', { name: '终端选项' }))
    await user.hover(screen.getByRole('button', { name: '会话保活说明' }))

    expect(await screen.findByText('会话保活仅维持底层 SSH 连接；开启 Shell 空闲保护后，连接时会尝试注入 TMOUT=0。')).toBeInTheDocument()
  })

  it('closes dialog when close button clicked', async () => {
    const user = userEvent.setup()
    render(<SessionDialog {...defaultProps} />)

    const closeBtn = document.querySelector('[data-slot="dialog-close"]')
    if (closeBtn) await user.click(closeBtn)

    expect(defaultProps.onOpenChange).toHaveBeenCalled()
  })

  it('renders nothing when open is false', () => {
    render(<SessionDialog {...defaultProps} open={false} />)
    expect(screen.queryByText('新建会话')).not.toBeInTheDocument()
  })

  it('selects the default folder for a new session', async () => {
    const user = userEvent.setup()
    render(<SessionDialog {...defaultProps} folders={[
      { id: '1', name: '默认分组', parentId: null, isDefault: true },
      { id: '2', name: '生产环境', parentId: null, isDefault: false },
    ]} />)
    const inputs = screen.getAllByRole('textbox')
    await user.type(inputs[0], 'server')
    await user.type(inputs[1], '127.0.0.1')
    await user.type(inputs[2], 'root')
    await user.click(screen.getByRole('button', { name: '创建会话' }))
    expect(defaultProps.onSave).toHaveBeenCalledWith(expect.objectContaining({ folderId: '1' }))
  })

  it('preselects the preset folder when creating from a folder context menu', async () => {
    const user = userEvent.setup()
    render(<SessionDialog {...defaultProps} presetFolderId="2" folders={[
      { id: '1', name: '默认分组', parentId: null, isDefault: true },
      { id: '2', name: '生产环境', parentId: null, isDefault: false },
    ]} />)

    expect(within(screen.getByRole('combobox', { name: '分组' })).getByText('生产环境')).toBeInTheDocument()

    const inputs = screen.getAllByRole('textbox')
    await user.type(inputs[0], 'server')
    await user.type(inputs[1], '127.0.0.1')
    await user.type(inputs[2], 'root')
    await user.click(screen.getByRole('button', { name: '创建会话' }))
    expect(defaultProps.onSave).toHaveBeenCalledWith(expect.objectContaining({ folderId: '2' }))
  })

  it('keeps the edited session folder over a stale preset folder', () => {
    render(<SessionDialog {...defaultProps} presetFolderId="2" session={{
      id: '1', name: 'web-01', host: '10.0.0.1', port: 22, username: 'root', authMethod: 'password', keepAlive: 0, termType: 'xterm', folderId: '1',
    } as never} folders={[
      { id: '1', name: '默认分组', parentId: null, isDefault: true },
      { id: '2', name: '生产环境', parentId: null, isDefault: false },
    ]} />)

    expect(within(screen.getByRole('combobox', { name: '分组' })).getByText('默认分组（默认）')).toBeInTheDocument()
  })

  it('shows the selected folder label instead of its ID', () => {
    render(<SessionDialog {...defaultProps} folders={[
      { id: '1', name: '默认分组', parentId: null, isDefault: true },
      { id: '2', name: '生产环境', parentId: null, isDefault: false },
    ]} />)

    const folderSelect = screen.getByRole('combobox', { name: '分组' })
    expect(within(folderSelect).getByText('默认分组（默认）')).toBeInTheDocument()
    expect(within(folderSelect).queryByText('1')).not.toBeInTheDocument()
  })

  it('shows key list failures inline without toast', async () => {
    listKeys.mockRejectedValueOnce(new Error('key list failed'))
    render(<SessionDialog {...defaultProps} session={{
      id: '1', name: 'key-host', host: '10.0.0.1', port: 22, username: 'root', authMethod: 'key', keepAlive: 0, termType: 'xterm', folderId: null,
    } as never} />)
    expect(await screen.findByRole('alert')).toHaveTextContent('key list failed')
    expect(screen.queryByText(/暂无可用密钥/)).not.toBeInTheDocument()
    expect(useToastStore.getState().toasts).toHaveLength(0)
  })

  it('closes dialog after successful save without local failure toast', async () => {
    const user = userEvent.setup()
    const onOpenChange = vi.fn()
    defaultProps.onSave.mockResolvedValueOnce(undefined)
    render(<SessionDialog {...defaultProps} onOpenChange={onOpenChange} />)
    const inputs = screen.getAllByRole('textbox')
    await user.type(inputs[0], 'test')
    await user.type(inputs[1], '10.0.0.1')
    await user.type(inputs[2], 'root')
    await user.click(screen.getByRole('button', { name: '创建会话' }))
    await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false))
    expect(useToastStore.getState().toasts).toEqual([])
  })

  it('shows keep-existing password placeholder when editing', () => {
    render(<SessionDialog {...defaultProps} session={{
      id: '1', name: 's', host: 'h', port: 22, username: 'u', authMethod: 'password', keepAlive: 0, termType: 'xterm', folderId: null,
    }} />)
    expect(screen.getByPlaceholderText('留空则保留原密码')).toBeInTheDocument()
  })

  it('requires a key selection for key auth before save', async () => {
    const user = userEvent.setup()
    listKeys.mockResolvedValueOnce([{ id: 1, name: 'prod', type: 'ed25519' }])
    render(<SessionDialog {...defaultProps} session={{
      id: '1', name: 'key-host', host: '10.0.0.1', port: 22, username: 'root', authMethod: 'key', keepAlive: 0, termType: 'xterm', folderId: null,
    }} />)
    await user.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('请选择 SSH 密钥')
    expect(defaultProps.onSave).not.toHaveBeenCalled()
  })

  it('ignores key responses from an older dialog generation', async () => {
    const first = deferred<Array<{ id: number; name: string; type: string }>>()
    const second = deferred<Array<{ id: number; name: string; type: string }>>()
    listKeys.mockImplementationOnce(() => first.promise).mockImplementationOnce(() => second.promise)
    const props = { ...defaultProps, session: { id: '1', name: 'key-host', host: '10.0.0.1', port: 22, username: 'root', authMethod: 'key', keepAlive: 0, termType: 'xterm', folderId: null } as never }
    const view = render(<SessionDialog {...props} />)
    await waitFor(() => expect(listKeys).toHaveBeenCalledTimes(1))
    view.rerender(<SessionDialog {...props} open={false} />)
    view.rerender(<SessionDialog {...props} />)
    await waitFor(() => expect(listKeys).toHaveBeenCalledTimes(2))
    await act(async () => { second.resolve([{ id: 2, name: 'new-key', type: 'ed25519' }]); await Promise.resolve() })
    await act(async () => { first.resolve([{ id: 1, name: 'old-key', type: 'rsa' }]); await Promise.resolve() })
    await userEvent.click(screen.getByRole('combobox', { name: 'SSH 密钥' }))
    expect(await screen.findByRole('option', { name: 'new-key (ed25519)' })).toBeInTheDocument()
    expect(screen.queryByRole('option', { name: 'old-key (rsa)' })).not.toBeInTheDocument()
  })

  it('keeps the save lease while isolating completion after the session target changes', async () => {
    const save = deferred<void>()
    const onOpenChange = vi.fn()
    const onSave = vi.fn(() => save.promise)
    const view = render(<SessionDialog {...defaultProps} onOpenChange={onOpenChange} session={{
      id: '1', name: 'host', host: '10.0.0.1', port: 22, username: 'root', authMethod: 'password', keepAlive: 0, termType: 'xterm', folderId: null,
    }} onSave={onSave} />)
    await userEvent.click(screen.getByRole('button', { name: '保存' }))
    view.rerender(<SessionDialog {...defaultProps} onOpenChange={onOpenChange} session={{
      id: '2', name: 'new-host', host: '10.0.0.2', port: 22, username: 'admin', authMethod: 'password', keepAlive: 0, termType: 'xterm', folderId: null,
    }} onSave={onSave} />)
    expect(screen.getByLabelText('名称')).toHaveValue('new-host')
    expect(screen.getByRole('button', { name: '保存中...' })).toBeDisabled()
    fireEvent.click(screen.getByRole('button', { name: '保存中...' }))
    expect(onSave).toHaveBeenCalledOnce()
    await act(async () => { save.resolve(); await Promise.resolve() })
    expect(onOpenChange).not.toHaveBeenCalledWith(false)
    expect(screen.getByRole('button', { name: '保存' })).toBeEnabled()
  })

  it('locks the form, blocks dismissal, and submits only once during save', async () => {
    const save = deferred<void>()
    const onSave = vi.fn(() => save.promise)
    const onOpenChange = vi.fn()
    render(<SessionDialog {...defaultProps} session={{
      id: '1', name: 'host', host: '10.0.0.1', port: 22, username: 'root', authMethod: 'password', keepAlive: 0, termType: 'xterm', folderId: null,
    }} onSave={onSave} onOpenChange={onOpenChange} />)
    const submit = screen.getByRole('button', { name: '保存' })
    act(() => {
      fireEvent.click(submit)
      fireEvent.click(submit)
    })
    expect(onSave).toHaveBeenCalledOnce()
    expect(screen.getByLabelText('名称')).toBeDisabled()
    fireEvent.keyDown(screen.getByRole('dialog'), { key: 'Escape' })
    expect(onOpenChange).not.toHaveBeenCalledWith(false)
    await act(async () => { save.resolve(); await Promise.resolve() })
    await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false))
  })

})

function deferred<T>() {
  let resolve!: (value: T) => void
  const promise = new Promise<T>((resolvePromise) => { resolve = resolvePromise })
  return { promise, resolve }
}
