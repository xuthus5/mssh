import { act, fireEvent, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import FilePanel from '@/components/file/FilePanel'
import { useFileTransfer } from '@/hooks/useFileTransfer'
import { __clearHandlers, __registerHandler } from '@/test/__mocks__/wails-runtime'

const handlers = {
  onClose: vi.fn(), onNavigateTo: vi.fn(), onNavigateUp: vi.fn(), onDelete: vi.fn(),
  onRename: vi.fn(), onMakeDir: vi.fn(), onCreateFile: vi.fn(), onUpload: vi.fn(), onDownload: vi.fn(),
  onDismissActionError: vi.fn(), onDismissError: vi.fn(), onToggleHiddenFiles: vi.fn(),
  onLoadDirectory: vi.fn(async () => []),
  transferActionPending: null, onSyncCurrentDirectory: vi.fn(), syncingCurrentDirectory: false,
}

describe('FilePanel SFTP views', () => {
  beforeEach(() => {
    __clearHandlers()
    vi.clearAllMocks()
  })

  it('filters hidden files and switches between list and tree views', async () => {
    const user = userEvent.setup()
    render(<FilePanel open files={[
      { name: '.env', path: '/.env', size: 10, modified: '', isDir: false },
      { name: 'src', path: '/src', size: 0, modified: '', isDir: true },
    ]} currentPath="/" loading={false} dropTargetId="drop-zone" showHiddenFiles={false} defaultView="list" {...handlers} />)

    expect(screen.queryByText('.env')).not.toBeInTheDocument()
    expect(screen.getByRole('table')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: '同步当前目录' }))
    expect(handlers.onSyncCurrentDirectory).toHaveBeenCalledOnce()
    expect(screen.queryByRole('button', { name: '安装自动跟随脚本' })).not.toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: '树状视图' }))
    expect(screen.getByRole('tree', { name: '远程文件树' })).toBeInTheDocument()
    expect(screen.queryByText('.env')).not.toBeInTheDocument()
  })

  it('hides the sync-current-directory button while OSC 7 follows the terminal', () => {
    render(<FilePanel open files={[]} currentPath="/" loading={false} dropTargetId="drop-zone" showHiddenFiles={false}
      defaultView="list" {...handlers} followsTerminalDirectory />)
    expect(screen.queryByRole('button', { name: '同步当前目录' })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: '关闭' })).toBeInTheDocument()
  })

  it('shows a directory load error for a manually entered missing path', async () => {
    const user = userEvent.setup()
    const listDirectory = vi.fn(async (_sessionID: number, path: string) => {
      if (path === '/missing') throw new Error('no such file or directory')
      return []
    })
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.ListDir', listDirectory)
    function ManualPathPanel() {
      const transfer = useFileTransfer(1)
      return <FilePanel {...handlers} open files={transfer.files} currentPath={transfer.currentPath} loading={transfer.loading} error={transfer.error}
        onDismissError={transfer.dismissError} dropTargetId="drop-zone" showHiddenFiles={false} defaultView="list" onNavigateTo={transfer.navigateTo}
        onNavigateUp={transfer.navigateUp} onLoadDirectory={transfer.loadDirectory} />
    }
    render(<ManualPathPanel />)

    const input = screen.getByRole('textbox', { name: '目录路径' })
    await user.clear(input)
    await user.type(input, '/missing{Enter}')

    expect(await screen.findByText('目录加载失败')).toBeInTheDocument()
    expect(screen.getByText(/no such file or directory/)).toBeInTheDocument()
    expect(listDirectory).toHaveBeenCalledWith(1, '/missing')

    await user.click(screen.getByRole('button', { name: '关闭提示' }))
    expect(screen.queryByText('目录加载失败')).not.toBeInTheDocument()
    expect(screen.queryByText(/no such file or directory/)).not.toBeInTheDocument()
  })

  it('uses the configured tree view and shows hidden files', () => {
    render(<FilePanel open files={[
      { name: '.ssh', path: '/.ssh', size: 0, modified: '', isDir: true },
    ]} currentPath="/" loading={false} dropTargetId="drop-zone" showHiddenFiles defaultView="tree" {...handlers} />)

    expect(screen.getByRole('tree', { name: '远程文件树' })).toBeInTheDocument()
    expect(screen.getByText('.ssh')).toBeInTheDocument()
  })

  it('navigates to the parent directory from the .. row', async () => {
    const user = userEvent.setup()
    const view = render(<FilePanel open files={[{ name: 'a.txt', path: '/srv/a.txt', size: 1, modified: '', isDir: false }]}
      currentPath="/srv" loading={false} dropTargetId="drop-zone" showHiddenFiles={false} defaultView="list" {...handlers} />)

    expect(screen.queryByRole('button', { name: '编辑路径' })).not.toBeInTheDocument()
    expect(screen.getAllByRole('button', { name: '上级目录' })).toHaveLength(1)
    await user.click(screen.getByText('..'))
    expect(handlers.onNavigateUp).toHaveBeenCalledOnce()

    view.rerender(<FilePanel open files={[]} currentPath="/empty" loading={false} dropTargetId="drop-zone" showHiddenFiles={false} defaultView="list" {...handlers} />)
    expect(screen.getByText('..')).toBeInTheDocument()
    expect(screen.getByText('空目录')).toBeInTheDocument()
  })

  it('keeps delete confirm open and shows inline failure without toast', async () => {
    const { useToastStore } = await import('@/components/ui/toast')
    useToastStore.setState({ toasts: [] })
    const onDelete = vi.fn(async () => { throw new Error('delete boom') })
    const user = userEvent.setup()
    render(<FilePanel open files={[
      { name: 'a.txt', path: '/a.txt', size: 1, modified: '', isDir: false },
    ]} currentPath="/" loading={false} dropTargetId="drop-zone" showHiddenFiles defaultView="list" {...handlers} onDelete={onDelete} />)
    fireEvent.contextMenu(screen.getByText('a.txt'))
    await user.click(await screen.findByRole('menuitem', { name: '删除' }))
    await user.click(screen.getByRole('button', { name: '删除' }))
    expect(await screen.findByText('删除文件失败: delete boom')).toBeInTheDocument()
    expect(screen.getByRole('alertdialog')).toBeInTheDocument()
    expect(useToastStore.getState().toasts.filter((item) => item.type === 'error')).toHaveLength(0)
  })

  it('surfaces mkdir failures panel-owned without toast', async () => {
    const { useToastStore } = await import('@/components/ui/toast')
    useToastStore.setState({ toasts: [] })
    const onMakeDir = vi.fn(async () => { throw new Error('mkdir boom') })
    const user = userEvent.setup()
    render(<FilePanel open files={[]} currentPath="/" loading={false} dropTargetId="drop-zone" showHiddenFiles={false} defaultView="list" {...handlers} onMakeDir={onMakeDir} />)
    await user.click(screen.getByRole('button', { name: '新建文件夹' }))
    await user.type(screen.getByPlaceholderText('文件夹名'), 'logs')
    await user.click(screen.getByRole('button', { name: '确定' }))
    expect(await screen.findByText('创建目录失败: mkdir boom')).toBeInTheDocument()
    expect(useToastStore.getState().toasts.filter((item) => item.type === 'error')).toHaveLength(0)
  })

  it('dismisses the panel error banner from both sources', async () => {
    const dismissActionError = vi.fn()
    const onMakeDir = vi.fn(async () => { throw new Error('mkdir boom') })
    const props = { open: true, files: [], currentPath: '/', loading: false, dropTargetId: 'drop-zone', showHiddenFiles: false, defaultView: 'list' as const, ...handlers, onMakeDir }
    const view = render(<FilePanel {...props} />)
    const user = userEvent.setup()

    await user.click(screen.getByRole('button', { name: '新建文件夹' }))
    await user.type(screen.getByPlaceholderText('文件夹名'), 'logs')
    await user.click(screen.getByRole('button', { name: '确定' }))
    expect(await screen.findByText('创建目录失败: mkdir boom')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: '关闭提示' }))
    expect(screen.queryByText('创建目录失败: mkdir boom')).not.toBeInTheDocument()

    view.rerender(<FilePanel {...props} actionError="上传失败: boom" onDismissActionError={dismissActionError} />)
    expect(screen.getByText('上传失败: boom')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: '关闭提示' }))
    expect(dismissActionError).toHaveBeenCalledOnce()
  })

  it('shows external actionError banner', () => {
    render(<FilePanel open files={[]} currentPath="/" loading={false} dropTargetId="drop-zone" showHiddenFiles={false} defaultView="list" actionError="选择上传文件失败: picker unavailable" {...handlers} />)
    expect(screen.getByText('选择上传文件失败: picker unavailable')).toBeInTheDocument()
  })

  it('keeps the mkdir lease across panel and path changes', async () => {
    const pending = deferred<void>()
    const onMakeDir = vi.fn()
      .mockImplementationOnce(() => pending.promise)
      .mockResolvedValueOnce(undefined)
    const props = { open: true, files: [], currentPath: '/', loading: false, dropTargetId: 'drop-zone', showHiddenFiles: false, defaultView: 'list' as const, ...handlers, onMakeDir }
    const view = render(<FilePanel {...props} />)
    const user = userEvent.setup()
    await user.click(screen.getByRole('button', { name: '新建文件夹' }))
    await user.type(screen.getByPlaceholderText('文件夹名'), 'old')
    await user.click(screen.getByRole('button', { name: '确定' }))
    view.rerender(<FilePanel {...props} open={false} />)
    view.rerender(<FilePanel {...props} open currentPath="/next" />)

    expect(screen.getByPlaceholderText('文件夹名')).toBeDisabled()
    expect(screen.getByRole('button', { name: '确定' })).toBeDisabled()
    expect(screen.getByRole('button', { name: '新建文件夹' })).toBeDisabled()
    await act(async () => pending.resolve())

    await user.type(screen.getByPlaceholderText('文件夹名'), 'new')
    await user.click(screen.getByRole('button', { name: '确定' }))
    expect(onMakeDir).toHaveBeenNthCalledWith(2, 'new')
  })

  it('keeps the rename lease across panel changes and blocks closing', async () => {
    const pending = deferred<void>()
    const onRename = vi.fn(() => pending.promise)
    const props = { open: true, files: [{ name: 'a.txt', path: '/a.txt', size: 1, modified: '', isDir: false }], currentPath: '/', loading: false, dropTargetId: 'drop-zone', showHiddenFiles: false, defaultView: 'list' as const, ...handlers, onRename }
    const view = render(<FilePanel {...props} />)
    const user = userEvent.setup()
    fireEvent.contextMenu(screen.getByText('a.txt'))
    await user.click(await screen.findByRole('menuitem', { name: '重命名' }))
    await user.click(screen.getByRole('button', { name: '保存' }))
    expect(screen.getByRole('button', { name: '保存' })).toBeDisabled()
    expect(within(screen.getByRole('dialog')).getByRole('textbox')).toBeDisabled()
    await user.keyboard('{Escape}')
    expect(screen.getByRole('dialog')).toBeInTheDocument()
    view.rerender(<FilePanel {...props} open={false} />)
    view.rerender(<FilePanel {...props} open />)
    expect(screen.getByRole('button', { name: '保存' })).toBeDisabled()
    await act(async () => pending.resolve())
    expect(screen.getByRole('dialog')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '保存' })).toBeEnabled()
  })

  it('deduplicates rapid mkdir submissions', async () => {
    const pending = deferred<void>()
    const onMakeDir = vi.fn(() => pending.promise)
    render(<FilePanel open files={[]} currentPath="/" loading={false} dropTargetId="drop-zone" showHiddenFiles={false} defaultView="list" {...handlers} onMakeDir={onMakeDir} />)
    await userEvent.click(screen.getByRole('button', { name: '新建文件夹' }))
    await userEvent.type(screen.getByPlaceholderText('文件夹名'), 'logs')
    const submit = screen.getByRole('button', { name: '确定' })
    act(() => {
      fireEvent.click(submit)
      fireEvent.click(submit)
    })
    expect(onMakeDir).toHaveBeenCalledOnce()
    await act(async () => pending.resolve())
  })

  it('disables directory writes during an external lease without trapping the panel', () => {
    render(<FilePanel open files={[]} currentPath="/srv" loading={false} dropTargetId="drop-zone" showHiddenFiles={false}
      defaultView="list" directoryMutationBusy {...handlers} />)

    expect(screen.getByRole('button', { name: '上传' })).toBeDisabled()
    expect(screen.getByRole('button', { name: '新建文件夹' })).toBeDisabled()
    expect(screen.getByRole('button', { name: '刷新' })).toBeEnabled()
    expect(screen.getByRole('button', { name: '关闭' })).toBeEnabled()
  })

  it('blocks actions and direct activation for a path under mutation', async () => {
    const onDownload = vi.fn()
    const onNavigateTo = vi.fn()
    const file = { name: 'app.log', path: '/srv/app.log', size: 1, modified: '', isDir: false }
    render(<FilePanel open files={[file]} currentPath="/srv" loading={false} dropTargetId="drop-zone" showHiddenFiles={false}
      defaultView="list" isMutationBusy={(entry) => entry.path === file.path} {...handlers}
      onDownload={onDownload} onNavigateTo={onNavigateTo} />)
    const user = userEvent.setup()

    await user.click(screen.getByText('app.log'))
    fireEvent.contextMenu(screen.getByText('app.log'))
    expect(await screen.findByRole('menuitem', { name: '下载' })).toHaveAttribute('aria-disabled', 'true')
    expect(screen.getByRole('menuitem', { name: '重命名' })).toHaveAttribute('aria-disabled', 'true')
    expect(screen.getByRole('menuitem', { name: '删除' })).toHaveAttribute('aria-disabled', 'true')
    await user.keyboard('{Escape}')
    await user.dblClick(screen.getByText('app.log'))
    expect(onDownload).not.toHaveBeenCalled()
    expect(onNavigateTo).not.toHaveBeenCalled()
  })

  it('keeps cancellation available when another panel acquires the selected path lease', async () => {
    const file = { name: 'src', path: '/srv/src', size: 0, modified: '', isDir: true }
    const props = { open: true, files: [file], currentPath: '/srv', loading: false, dropTargetId: 'drop-zone', showHiddenFiles: false, defaultView: 'list' as const, ...handlers }
    const view = render(<FilePanel {...props} />)
    const user = userEvent.setup()
    fireEvent.contextMenu(screen.getByText('src'))
    await user.click(await screen.findByRole('menuitem', { name: '删除' }))

    view.rerender(<FilePanel {...props} isMutationBusy={(entry) => entry.path === file.path} />)
    expect(screen.getByRole('button', { name: '删除' })).toBeDisabled()
    expect(screen.getByRole('button', { name: '取消' })).toBeEnabled()
    await user.click(screen.getByRole('button', { name: '取消' }))
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
  })

  it('passes directory identity to rename and delete mutations', async () => {
    const onRename = vi.fn(async () => undefined)
    const onDelete = vi.fn(async () => undefined)
    const file = { name: 'src', path: '/srv/src', size: 0, modified: '', isDir: true }
    render(<FilePanel open files={[file]} currentPath="/srv" loading={false} dropTargetId="drop-zone" showHiddenFiles={false}
      defaultView="list" {...handlers} onRename={onRename} onDelete={onDelete} />)
    const user = userEvent.setup()
    fireEvent.contextMenu(screen.getByText('src'))
    await user.click(await screen.findByRole('menuitem', { name: '重命名' }))
    const renameInput = within(screen.getByRole('dialog')).getByRole('textbox')
    await user.clear(renameInput)
    await user.type(renameInput, 'renamed')
    await user.click(screen.getByRole('button', { name: '保存' }))
    expect(onRename).toHaveBeenCalledWith('/srv/src', 'renamed', true)

    fireEvent.contextMenu(screen.getByText('src'))
    await user.click(await screen.findByRole('menuitem', { name: '删除' }))
    await user.click(screen.getByRole('button', { name: '删除' }))
    expect(onDelete).toHaveBeenCalledWith('/srv/src', true)
  })

  it('keeps only upload, mkdir, refresh and the view switch in the toolbar', () => {
    render(<FilePanel open files={[{ name: 'a.txt', path: '/a.txt', size: 1, modified: '', isDir: false }]}
      currentPath="/" loading={false} dropTargetId="drop-zone" showHiddenFiles={false} defaultView="list" {...handlers} />)

    expect(screen.getByRole('button', { name: '上传' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '新建文件夹' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '刷新' })).toBeInTheDocument()
    expect(screen.getByRole('group', { name: '文件视图' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '下载' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '重命名' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '删除' })).not.toBeInTheDocument()
  })

  it('places the hidden-files toggle after refresh with matching button styles', async () => {
    const onToggleHiddenFiles = vi.fn()
    const onNavigateTo = vi.fn()
    const props = { open: true, files: [], currentPath: '/srv', loading: false, dropTargetId: 'drop-zone', showHiddenFiles: false, defaultView: 'list' as const, ...handlers, onToggleHiddenFiles, onNavigateTo }
    const view = render(<FilePanel {...props} />)
    const user = userEvent.setup()

    const toolbarLabels = screen.getAllByRole('button').map((button) => button.textContent ?? button.getAttribute('aria-label'))
    expect(toolbarLabels.indexOf('显示隐藏文件')).toBe(toolbarLabels.indexOf('刷新') + 1)

    const upload = screen.getByRole('button', { name: '上传' })
    const refresh = screen.getByRole('button', { name: '刷新' })
    const hidden = screen.getByRole('button', { name: '显示隐藏文件' })
    expect(refresh.className).toBe(upload.className)
    expect(hidden.className).toBe(upload.className)
    expect(hidden).toHaveAttribute('aria-pressed', 'false')

    await user.click(refresh)
    expect(onNavigateTo).toHaveBeenCalledWith('/srv')
    await user.click(hidden)
    expect(onToggleHiddenFiles).toHaveBeenCalledOnce()

    view.rerender(<FilePanel {...props} showHiddenFiles />)
    expect(screen.getByRole('button', { name: '显示隐藏文件' })).toHaveAttribute('aria-pressed', 'true')
  })

  it('offers download, create and directory actions from the row context menu', async () => {
    const onDownload = vi.fn()
    const onCreateFile = vi.fn(async () => undefined)
    render(<FilePanel open files={[
      { name: 'a.txt', path: '/a.txt', size: 1, modified: '', isDir: false },
      { name: 'src', path: '/src', size: 0, modified: '', isDir: true },
    ]} currentPath="/srv" loading={false} dropTargetId="drop-zone" showHiddenFiles={false} defaultView="list"
      {...handlers} onDownload={onDownload} onCreateFile={onCreateFile} />)
    const user = userEvent.setup()

    fireEvent.contextMenu(screen.getByText('a.txt'))
    expect(await screen.findByRole('menuitem', { name: '下载' })).not.toHaveAttribute('aria-disabled', 'true')
    await user.click(screen.getByRole('menuitem', { name: '下载' }))
    expect(onDownload).toHaveBeenCalledWith('/a.txt')

    fireEvent.contextMenu(screen.getByText('a.txt'))
    await user.click(await screen.findByRole('menuitem', { name: '新建文件夹' }))
    expect(screen.getByPlaceholderText('文件夹名')).toBeInTheDocument()

    fireEvent.contextMenu(screen.getByText('a.txt'))
    await user.click(await screen.findByRole('menuitem', { name: '新建文件' }))
    await user.type(screen.getByRole('textbox', { name: '文件名' }), 'notes.md')
    await user.click(screen.getByRole('button', { name: '创建' }))
    expect(onCreateFile).toHaveBeenCalledWith('notes.md')

    fireEvent.contextMenu(screen.getByText('src'))
    expect(await screen.findByRole('menuitem', { name: '下载' })).toHaveAttribute('aria-disabled', 'true')
  })

  it('surfaces create-file failures inline without toast', async () => {
    const { useToastStore } = await import('@/components/ui/toast')
    useToastStore.setState({ toasts: [] })
    const onCreateFile = vi.fn(async () => { throw new Error('create boom') })
    render(<FilePanel open files={[{ name: 'a.txt', path: '/a.txt', size: 1, modified: '', isDir: false }]}
      currentPath="/srv" loading={false} dropTargetId="drop-zone" showHiddenFiles={false} defaultView="list"
      {...handlers} onCreateFile={onCreateFile} />)
    const user = userEvent.setup()

    fireEvent.contextMenu(screen.getByText('a.txt'))
    await user.click(await screen.findByRole('menuitem', { name: '新建文件' }))
    await user.type(screen.getByRole('textbox', { name: '文件名' }), 'notes.md')
    await user.click(screen.getByRole('button', { name: '创建' }))

    expect(await screen.findByText('创建文件失败: create boom')).toBeInTheDocument()
    expect(screen.getByRole('dialog')).toBeInTheDocument()
    expect(useToastStore.getState().toasts.filter((item) => item.type === 'error')).toHaveLength(0)
  })
})

function deferred<T>() {
  let resolve!: (value: T) => void
  const promise = new Promise<T>((resolvePromise) => { resolve = resolvePromise })
  return { promise, resolve }
}
