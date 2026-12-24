import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { useToastStore } from '@/components/ui/toast'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const workspace = vi.hoisted(() => ({
  folders: [] as any[],
  sessions: [] as any[],
  createFolder: vi.fn(async () => {}),
  updateFolder: vi.fn(async () => {}),
  createSession: vi.fn(async () => {}),
  updateSession: vi.fn(async () => {}),
  moveSession: vi.fn(async () => {}),
  connect: vi.fn(async () => {}),
  loading: false,
  error: '',
  listFolders: vi.fn(async () => {}),
  listSessions: vi.fn(async () => {}),
}))
const macroService = vi.hoisted(() => ({
  List: vi.fn(),
  ListGroups: vi.fn(),
  Execute: vi.fn(),
  Create: vi.fn(),
  Update: vi.fn(),
  Delete: vi.fn(),
  CreateGroup: vi.fn(),
  UpdateGroup: vi.fn(),
  DeleteGroup: vi.fn(),
}))
const logger = vi.hoisted(() => ({ debug: vi.fn(), error: vi.fn() }))

vi.mock('@/hooks/SessionWorkspaceContext', () => ({ useSessionWorkspace: () => workspace }))
vi.mock('@/hooks/useResizablePanel', () => ({ useResizablePanel: () => ({ width: 280, collapsed: false, displayedWidth: 280, resizeHandleProps: {} }) }))
vi.mock('@/lib/logger', () => ({ logger }))
vi.mock('@/lib/confirmDialog', () => ({ requestConfirm: vi.fn(async () => true) }))
vi.mock('@/lib/wails', () => ({ MacroService: macroService }))
vi.mock('@/components/session/SessionTree', () => ({
  default: (props: any) => <div>
    <span data-testid="tree-state">folders:{props.folders.map((item: any) => item.name).join(',')}|sessions:{props.sessions.map((item: any) => item.name).join(',')}|reveal:{String(props.revealAll)}</span>
    <span data-testid="tree-expanded">expanded:{(props.expandedFolderIDs ?? []).join(',')}</span>
    <button type="button" onClick={() => props.onExpandedFolderIDsChange?.(['parent'])}>tree-remember</button>
    <button type="button" onClick={() => props.onEditSession?.(props.sessions[0])}>tree-edit</button>
    <button type="button" onClick={() => props.onCreateSessionInFolder?.('child')}>tree-create-in-folder</button>
    <button type="button" onClick={() => props.onSelectFolder?.('child')}>tree-select</button>
    <button type="button" onClick={() => props.onMoveToFolder?.(props.sessions[0]?.id, 'child')}>tree-move</button>
  </div>,
}))
vi.mock('@/components/layout/SidebarDialogs', () => ({
  SidebarDialogs: (props: any) => <div>
    <span data-testid="session-dialog">session:{String(props.sessionDialogOpen)}:{props.editingSession?.name ?? 'new'}:preset-{props.sessionPresetFolderId ?? 'none'}</span>
    <button type="button" onClick={() => void props.onSaveSession(sessionDraft)}>session-save</button>
    <button type="button" onClick={() => props.onSessionOpenChange(false)}>session-close</button>
    <span data-testid="folder-dialog">folder:{String(props.folderDialogOpen)}:{props.editingFolder?.name ?? 'new'}</span>
    <input aria-label="mock-folder-name" value={props.folderName} onChange={(event) => props.setFolderName(event.target.value)} />
    {props.folderError ? <p role="alert">{props.folderError}</p> : null}
    <button type="button" onClick={props.onCreateOrUpdateFolder}>folder-submit</button>
    <button type="button" onClick={() => props.onFolderOpenChange(false)}>folder-close</button>
  </div>,
}))

import Sidebar from '@/components/layout/Sidebar'
import { MacrosWorkspace } from '@/components/layout/MacrosWorkspace'
import { useLanguageStore } from '@/i18n'
import { useAppStore } from '@/store/appStore'

const folders = [
  { id: 'parent', name: 'Production', parentId: null, isDefault: true },
  { id: 'child', name: 'Databases', parentId: 'parent', isDefault: false },
]
const sessions = [
  { id: 'root', name: 'Root node', host: 'root.internal', port: 22, username: 'root', authMethod: 'password', keepAlive: 30, termType: 'xterm', folderId: null },
  { id: 'db', name: 'Database', host: 'db.internal', port: 22, username: 'dba', authMethod: 'key', keepAlive: 30, termType: 'xterm', folderId: 'child' },
]
const sessionDraft = { name: 'Saved', host: 'saved.internal', port: 22, username: 'root', authMethod: 'password', keepAlive: 30, termType: 'xterm', folderId: null }

describe('Sidebar behavior', () => {
  afterEach(() => {
    useLanguageStore.getState().setLanguage('zh-CN')
  })

  beforeEach(() => {
    Object.assign(workspace, { folders: [...folders], sessions: [...sessions], loading: false, error: '' })
    for (const value of Object.values(workspace)) if (typeof value === 'function' && 'mockClear' in value) value.mockClear()
    macroService.List.mockReset().mockResolvedValue([])
    macroService.ListGroups.mockReset().mockResolvedValue([{ id: 1, name: '默认分组', is_default: true, sort_order: 0, created_at: '', updated_at: '' }])
    macroService.Execute.mockReset().mockResolvedValue(undefined)
    macroService.Create.mockReset().mockResolvedValue(null)
    macroService.Update.mockReset().mockResolvedValue(undefined)
    macroService.Delete.mockReset().mockResolvedValue(undefined)
    macroService.CreateGroup.mockReset().mockResolvedValue(null)
    macroService.UpdateGroup.mockReset().mockResolvedValue(undefined)
    macroService.DeleteGroup.mockReset().mockResolvedValue(undefined)
    logger.debug.mockClear()
    logger.error.mockClear()
    useAppStore.setState({ tabs: [], activeSurface: { type: 'workspace', id: 'sessions' }, activePaneId: null, workspaceTab: 'sessions', overviewSection: 'sessions', overviewReturnSurface: null, sessionTreeExpandedFolderIDs: [] })
  })

  it('filters sessions with folder ancestry and retries failed loads', async () => {
    const user = userEvent.setup()
    const selectFolder = vi.fn()
    window.addEventListener('mssh:select-folder', selectFolder)
    const { unmount } = render(<Sidebar />)

    await user.type(screen.getByPlaceholderText('搜索会话...'), 'db.internal')
    expect(screen.getByText('匹配 1 个会话')).toBeInTheDocument()
    expect(screen.getByTestId('tree-state')).toHaveTextContent('folders:Production,Databases|sessions:Database|reveal:true')

    await user.clear(screen.getByPlaceholderText('搜索会话...'))
    await user.type(screen.getByPlaceholderText('搜索会话...'), 'production')
    expect(screen.getByTestId('tree-state')).toHaveTextContent('folders:Production|sessions:')
    await user.click(screen.getByRole('button', { name: 'tree-select' }))
    expect(selectFolder).toHaveBeenCalled()
    unmount()
    window.removeEventListener('mssh:select-folder', selectFolder)

    workspace.error = 'load failed'
    render(<Sidebar />)
    await user.click(screen.getByRole('button', { name: '重试' }))
    expect(workspace.listFolders).toHaveBeenCalled()
    expect(workspace.listSessions).toHaveBeenCalled()
  })

  it('clears the session search and returns focus to the input', async () => {
    const user = userEvent.setup()
    render(<Sidebar />)

    const searchInput = screen.getByPlaceholderText('搜索会话...')
    expect(screen.queryByRole('button', { name: '清空会话搜索' })).not.toBeInTheDocument()

    await user.type(searchInput, 'db.internal')
    expect(screen.getByText('匹配 1 个会话')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: '清空会话搜索' }))

    expect(searchInput).toHaveValue('')
    expect(searchInput).toHaveFocus()
    expect(screen.getByText('共 2 个会话')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '清空会话搜索' })).not.toBeInTheDocument()
  })

  it('remembers session tree expanded folders across sidebar tab switches', async () => {
    const user = userEvent.setup()
    render(<Sidebar />)

    expect(screen.getByTestId('tree-expanded')).toHaveTextContent('expanded:')
    await user.click(screen.getByRole('button', { name: 'tree-remember' }))
    expect(screen.getByTestId('tree-expanded')).toHaveTextContent('expanded:parent')

    act(() => useAppStore.getState().activateWorkspace('macros'))
    expect(screen.queryByTestId('tree-expanded')).not.toBeInTheDocument()
    act(() => useAppStore.getState().activateWorkspace('sessions'))

    expect(screen.getByTestId('tree-expanded')).toHaveTextContent('expanded:parent')
  })

  it('wires session drag moves to the workspace mutation', async () => {
    const user = userEvent.setup()
    render(<Sidebar />)

    await user.click(screen.getByRole('button', { name: 'tree-move' }))

    expect(workspace.moveSession).toHaveBeenCalledWith('root', 'child')
  })

  it('coordinates folder and session dialogs', async () => {
    const user = userEvent.setup()
    render(<Sidebar />)

    act(() => window.dispatchEvent(new CustomEvent('mssh:new-folder')))
    useToastStore.setState({ toasts: [] })
    await user.click(screen.getByRole('button', { name: 'folder-submit' }))
    expect(workspace.createFolder).not.toHaveBeenCalled()
    expect(screen.getByRole('alert')).toHaveTextContent('请输入分组名称')
    expect(useToastStore.getState().toasts).toHaveLength(0)
    await user.type(screen.getByLabelText('mock-folder-name'), '  Ops  ')
    await user.click(screen.getByRole('button', { name: 'folder-submit' }))
    expect(workspace.createFolder).toHaveBeenCalledWith('Ops', null)

    act(() => window.dispatchEvent(new CustomEvent('mssh:edit-folder', { detail: folders[1] })))
    await user.clear(screen.getByLabelText('mock-folder-name'))
    await user.type(screen.getByLabelText('mock-folder-name'), 'Data')
    await user.click(screen.getByRole('button', { name: 'folder-submit' }))
    expect(workspace.updateFolder).toHaveBeenCalledWith('child', 'Data')
    await user.click(screen.getByRole('button', { name: 'folder-close' }))
    expect(screen.getByTestId('folder-dialog')).toHaveTextContent('folder:false:new')

    act(() => window.dispatchEvent(new CustomEvent('mssh:new-session')))
    await user.click(screen.getByRole('button', { name: 'session-save' }))
    await waitFor(() => expect(workspace.createSession).toHaveBeenCalledWith(sessionDraft))
    act(() => window.dispatchEvent(new CustomEvent('mssh:edit-session', { detail: sessions[1] })))
    await user.click(screen.getByRole('button', { name: 'session-save' }))
    await waitFor(() => expect(workspace.updateSession).toHaveBeenCalledWith({ ...sessions[1], ...sessionDraft }))

    await user.click(screen.getByRole('button', { name: 'tree-edit' }))
    await waitFor(() => expect(screen.getByTestId('session-dialog')).toHaveTextContent('session:true:Root node'))
    await user.click(screen.getByRole('button', { name: 'session-close' }))
    expect(screen.getByTestId('session-dialog')).toHaveTextContent('session:false:new')

  })

  it('presets the session dialog folder from a folder context menu and resets it after', async () => {
    const user = userEvent.setup()
    render(<Sidebar />)

    await user.click(screen.getByRole('button', { name: 'tree-create-in-folder' }))
    expect(screen.getByTestId('session-dialog')).toHaveTextContent('session:true:new:preset-child')

    act(() => window.dispatchEvent(new CustomEvent('mssh:new-session')))
    expect(screen.getByTestId('session-dialog')).toHaveTextContent('session:true:new:preset-none')
  })

  it('keeps a newly opened session dialog when an older save completes', async () => {
    let resolveCreate: (() => void) | undefined
    workspace.createSession.mockImplementationOnce(() => new Promise<void>((resolve) => { resolveCreate = resolve }))
    render(<Sidebar />)

    act(() => window.dispatchEvent(new CustomEvent('mssh:new-session')))
    await userEvent.click(screen.getByRole('button', { name: 'session-save' }))
    act(() => window.dispatchEvent(new CustomEvent('mssh:edit-session', { detail: sessions[1] })))
    expect(screen.getByTestId('session-dialog')).toHaveTextContent('session:true:Database')
    await act(async () => {
      resolveCreate?.()
      await Promise.resolve()
    })
    expect(screen.getByTestId('session-dialog')).toHaveTextContent('session:true:Database')
  })

  it('does not paint an old folder failure into a newly selected folder', async () => {
    let rejectCreate: ((reason?: unknown) => void) | undefined
    workspace.createFolder.mockImplementationOnce(() => new Promise<void>((_, reject) => { rejectCreate = reject }))
    render(<Sidebar />)

    act(() => window.dispatchEvent(new CustomEvent('mssh:new-folder')))
    await userEvent.type(screen.getByLabelText('mock-folder-name'), 'Old')
    await userEvent.click(screen.getByRole('button', { name: 'folder-submit' }))
    act(() => window.dispatchEvent(new CustomEvent('mssh:edit-folder', { detail: folders[1] })))
    expect(screen.getByTestId('folder-dialog')).toHaveTextContent('folder:true:Databases')
    await act(async () => {
      rejectCreate?.(new Error('old folder failed'))
      await Promise.resolve()
    })
    expect(screen.getByTestId('folder-dialog')).toHaveTextContent('folder:true:Databases')
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  it('keeps the session tree mounted while refreshing existing data', () => {
    const { rerender } = render(<Sidebar />)
    const tree = screen.getByTestId('tree-state')

    workspace.loading = true
    rerender(<Sidebar />)

    expect(screen.getByTestId('tree-state')).toBe(tree)
  })

  it('loads, executes, creates, and deletes macros with failure handling', async () => {
    const user = userEvent.setup()
    const initial = { id: 1, name: 'Initial', shortcut: 'Ctrl+I', command: 'initial', group_id: 1 }
    const created = { id: 2, name: 'Created', shortcut: '', command: 'echo one\necho two', group_id: 1 }
    macroService.List.mockReset()
      .mockResolvedValueOnce([initial])
      .mockResolvedValueOnce([initial, created])
      .mockResolvedValueOnce([initial])
    useAppStore.setState({
      workspaceTab: 'macros',
      tabs: [{ id: 'tab-1', title: 'Terminal', type: 'terminal', terminalId: 'term-1', sessionId: 1, splitPaneIDs: ['term-1', 'pane-1'] }],
      connectionStatus: { 'term-1': 'connected', 'pane-1': 'connected' },
      activeSurface: { type: 'terminal', id: 'tab-1' },
      activePaneId: 'pane-1',
    })
    render(<Sidebar />)
    expect(await screen.findByText('Initial')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: '执行宏 Initial' }))
    expect(macroService.Execute).toHaveBeenCalledWith('pane-1', 'initial')
    useAppStore.setState({ activeSurface: { type: 'workspace', id: 'macros' } })
    await user.click(screen.getByRole('button', { name: '执行宏 Initial' }))
    expect(macroService.Execute).toHaveBeenCalledTimes(1)

    macroService.Create.mockResolvedValueOnce(created)
    await user.click(screen.getByRole('button', { name: '添加宏' }))
    await user.type(screen.getByLabelText('名称'), 'Created')
    await user.type(screen.getByLabelText('命令'), 'echo one{shift>}{enter}{/shift}echo two')
    await user.click(screen.getByRole('button', { name: '创建' }))
    expect(await screen.findByText('Created')).toBeInTheDocument()
    expect(macroService.Create).toHaveBeenCalledWith(expect.objectContaining({
      name: 'Created', command: 'echo one\necho two', group_id: 1,
    }))
    await user.click(screen.getByRole('button', { name: '删除 Created' }))
    await waitFor(() => expect(screen.queryByText('Created')).not.toBeInTheDocument())

    const unhandledRejection = vi.fn()
    window.addEventListener('unhandledrejection', unhandledRejection)
    useToastStore.setState({ toasts: [] })
    macroService.Create.mockRejectedValueOnce(new Error('create failed'))
    await user.click(screen.getByRole('button', { name: '添加宏' }))
    await user.type(screen.getByLabelText('名称'), 'Deploy')
    await user.type(screen.getByLabelText('命令'), 'deploy')
    await user.click(screen.getByRole('button', { name: '创建' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('保存宏失败: create failed')
    await new Promise((resolve) => setTimeout(resolve, 0))
    expect(screen.queryByText('Deploy')).not.toBeInTheDocument()
    expect(screen.getByLabelText('名称')).toHaveValue('Deploy')
    expect(useToastStore.getState().toasts.filter((item) => item.type === 'error')).toHaveLength(0)
    expect(unhandledRejection).not.toHaveBeenCalled()
    window.removeEventListener('unhandledrejection', unhandledRejection)
    await user.click(screen.getByRole('button', { name: '取消' }))

    useToastStore.setState({ toasts: [] })
    macroService.Delete.mockRejectedValueOnce(new Error('delete failed'))
    await user.click(screen.getByRole('button', { name: '删除 Initial' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('删除宏失败: delete failed')
    expect(screen.getByText('Initial')).toBeInTheDocument()
    expect(useToastStore.getState().toasts.filter((item) => item.type === 'error')).toHaveLength(0)

    useAppStore.setState({
      activeSurface: { type: 'terminal', id: 'tab-1' },
      activePaneId: null,
      tabs: [{ id: 'tab-1', title: 'host', type: 'terminal', terminalId: 'term-1', sessionId: 1 }],
      connectionStatus: { 'term-1': 'connected' },
    })
    macroService.Execute.mockRejectedValueOnce(new Error('execute failed'))
    await user.click(screen.getByRole('button', { name: '执行宏 Initial' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('执行宏失败: execute failed')
  })

  it('shares one macro mutation lease across sidebar and workspace surfaces', async () => {
    const deletion = deferred<void>()
    const initial = [{ id: 1, name: 'Initial', shortcut: '', command: 'initial', group_id: 1 }]
    macroService.List.mockReset()
      .mockResolvedValueOnce(initial)
      .mockResolvedValueOnce(initial)
      .mockResolvedValue([])
    macroService.Delete.mockImplementationOnce(() => deletion.promise)
    useAppStore.setState({ workspaceTab: 'macros', activeSurface: { type: 'workspace', id: 'macros' } })
    render(<><Sidebar /><MacrosWorkspace /></>)

    expect(await screen.findAllByText('Initial')).toHaveLength(2)
    const deleteButtons = screen.getAllByRole('button', { name: '删除 Initial' })
    await userEvent.click(deleteButtons[0])
    await waitFor(() => expect(macroService.Delete).toHaveBeenCalledOnce())
    expect(deleteButtons[0]).toBeDisabled()
    expect(deleteButtons[1]).toBeDisabled()
    for (const button of screen.getAllByRole('button', { name: '添加宏' })) expect(button).toBeDisabled()

    fireEvent.click(deleteButtons[1])
    expect(macroService.Delete).toHaveBeenCalledOnce()
    await act(async () => deletion.resolve())
    await waitFor(() => expect(screen.queryByText('Initial')).not.toBeInTheDocument())
  })

  it('logs macro loading failures', async () => {
    useAppStore.setState({ workspaceTab: 'macros' })
    macroService.List.mockRejectedValue(new Error('list failed'))
    render(<Sidebar />)
    await waitFor(() => expect(logger.error).toHaveBeenCalledWith('sidebar-macros load failed', expect.any(Error)))
  })

  it('keeps English macro action failures distinct from load failures', async () => {
    useLanguageStore.getState().setLanguage('en')
    useAppStore.setState({
      workspaceTab: 'macros',
      activeSurface: { type: 'workspace', id: 'macros' },
    })
    macroService.Create.mockRejectedValueOnce(new Error('create failed'))
    render(<Sidebar />)

    await userEvent.click(await screen.findByRole('button', { name: 'Add macro' }))
    await userEvent.type(screen.getByLabelText('Name'), 'Deploy')
    await userEvent.type(screen.getByLabelText('Command'), 'deploy')
    await userEvent.click(screen.getByRole('button', { name: 'Create' }))

    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('Failed to save macro: create failed')
    expect(alert).not.toHaveTextContent('Failed to load macros')
    expect(screen.queryByRole('button', { name: 'Retry' })).not.toBeInTheDocument()
  })

  it('navigates overview sections and returns to the previous workspace', async () => {
    useAppStore.setState({ activeSurface: { type: 'workspace', id: 'overview' }, overviewReturnSurface: null })
    render(<Sidebar />)

    expect(screen.getByRole('navigation', { name: '总览导航' })).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '密钥配置' }))
    expect(useAppStore.getState().overviewSection).toBe('keys')
    await userEvent.click(screen.getByRole('button', { name: '隧道配置' }))
    expect(useAppStore.getState().overviewSection).toBe('tunnels')
    await userEvent.click(screen.getByRole('button', { name: '串口' }))
    expect(useAppStore.getState().overviewSection).toBe('serial')
    await userEvent.click(screen.getByRole('button', { name: '审计日志' }))
    expect(useAppStore.getState().overviewSection).toBe('audit')
    await userEvent.click(screen.getByRole('button', { name: '返回工作区' }))
    expect(useAppStore.getState().activeSurface).toBeNull()
  })
})

function deferred<T>() {
  let resolve!: (value: T) => void
  const promise = new Promise<T>((resolvePromise) => { resolve = resolvePromise })
  return { promise, resolve }
}
