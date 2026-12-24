import { fireEvent, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'

vi.mock('@/components/ui/context-menu', () => ({
  ContextMenu: ({ children }: any) => <div>{children}</div>,
  ContextMenuTrigger: ({ children }: any) => <>{children}</>,
  ContextMenuContent: ({ children }: any) => <div>{children}</div>,
  ContextMenuItem: ({ children, onClick, disabled }: any) => <button type="button" disabled={disabled} onClick={onClick}>{children}</button>,
  ContextMenuSeparator: () => <hr />,
  ContextMenuSub: ({ children }: any) => <div>{children}</div>,
  ContextMenuSubTrigger: ({ children }: any) => <span>{children}</span>,
  ContextMenuSubContent: ({ children }: any) => <div>{children}</div>,
}))

import SessionTree from '@/components/session/SessionTree'
import { SESSION_DRAG_TYPE } from '@/lib/dragDrop'

const folders = [
  { id: 'f1', name: '生产环境', parentId: null, isDefault: false },
  { id: 'f2', name: '数据库', parentId: 'f1', isDefault: false },
]
const sessions = [
  { id: 's1', name: 'web-01', host: '10.0.0.1', port: 22, username: 'root', authMethod: 'password' as const, keepAlive: 30, termType: 'xterm', folderId: null },
  { id: 's2', name: 'db-01', host: '10.0.0.2', port: 22, username: 'dba', authMethod: 'key' as const, keepAlive: 30, termType: 'xterm', folderId: 'f2' },
]

describe('SessionTree behavior', () => {
  it('moves a session into a folder and back to the root by drag and drop', () => {
    const onMoveToFolder = vi.fn()
    const { rerender } = render(<SessionTree folders={folders} sessions={sessions} onConnect={vi.fn()} onMoveToFolder={onMoveToFolder} revealAll />)
    const source = screen.getByRole('treeitem', { name: 'web-01' })
    const target = screen.getByRole('treeitem', { name: /生产环境/ })
    const root = screen.getByRole('group', { name: '根目录' })
    const store = new Map<string, string>()
    const dataTransfer = {
      types: [] as string[],
      dropEffect: 'none',
      effectAllowed: 'all',
      setData: vi.fn((type: string, value: string) => { store.set(type, value); dataTransfer.types = [...store.keys()] }),
      getData: vi.fn((type: string) => store.get(type) ?? ''),
    }

    fireEvent.dragStart(source, { dataTransfer })
    expect(dataTransfer.getData(SESSION_DRAG_TYPE)).toBe('s1')
    fireEvent.dragOver(target, { dataTransfer })
    expect(target).toHaveClass('ring-primary/40')
    fireEvent.drop(target, { dataTransfer })
    expect(onMoveToFolder).toHaveBeenCalledWith('s1', 'f1')

    rerender(<SessionTree folders={folders} sessions={[{ ...sessions[0], folderId: 'f1' }, sessions[1]]} onConnect={vi.fn()} onMoveToFolder={onMoveToFolder} revealAll />)
    fireEvent.dragStart(screen.getByRole('treeitem', { name: 'web-01' }), { dataTransfer })
    fireEvent.dragOver(root, { dataTransfer })
    fireEvent.drop(root, { dataTransfer })
    expect(onMoveToFolder).toHaveBeenCalledWith('s1', null)
    expect(onMoveToFolder).toHaveBeenCalledTimes(2)
  })

  it('supports keyboard expansion, collapse, and folder selection', () => {
    const onSelectFolder = vi.fn()
    render(<SessionTree folders={folders} sessions={sessions} onConnect={vi.fn()} onSelectFolder={onSelectFolder} navigationOnly />)
    const folder = screen.getByRole('treeitem', { name: /生产环境/ })

    fireEvent.keyDown(folder, { key: 'Enter' })
    expect(onSelectFolder).toHaveBeenCalledWith('f1')
    expect(screen.getByText('数据库')).toBeInTheDocument()
    fireEvent.keyDown(folder, { key: 'ArrowLeft' })
    expect(screen.queryByText('数据库')).not.toBeInTheDocument()
    fireEvent.keyDown(folder, { key: 'ArrowRight' })
    expect(screen.getByText('数据库')).toBeInTheDocument()
    fireEvent.keyDown(folder, { key: ' ' })
    expect(screen.queryByText('数据库')).not.toBeInTheDocument()
  })

  it('connects from keyboard in navigation mode and reveals nested sessions', () => {
    const onConnect = vi.fn()
    const { rerender } = render(<SessionTree folders={[]} sessions={[sessions[0]]} onConnect={onConnect} navigationOnly />)
    fireEvent.keyDown(screen.getByRole('treeitem', { name: 'web-01' }), { key: 'Enter' })
    expect(onConnect).toHaveBeenCalledWith('s1')

    rerender(<SessionTree folders={folders} sessions={sessions} onConnect={onConnect} navigationOnly revealAll />)
    expect(screen.getByText('db-01')).toBeInTheDocument()
  })

  it('keeps keyboard actions aligned with the active descendant', async () => {
    const user = userEvent.setup()
    const onConnect = vi.fn()
    render(<SessionTree
      folders={[]}
      sessions={[sessions[0], { ...sessions[0], id: 's9', name: 'web-09' }]}
      onConnect={onConnect}
      navigationOnly
    />)
    const tree = screen.getByRole('tree')

    await user.click(screen.getByRole('treeitem', { name: 'web-01' }))
    await user.keyboard('{ArrowDown}{Enter}')

    expect(tree).toHaveFocus()
    expect(onConnect).toHaveBeenCalledOnce()
    expect(onConnect).toHaveBeenCalledWith('s9')
  })

  it('keeps the active row operable when the session catalog shrinks', () => {
    const onConnect = vi.fn()
    const additional = { ...sessions[0], id: 's9', name: 'web-09' }
    const { rerender } = render(<SessionTree folders={[]} sessions={[sessions[0], additional]} onConnect={onConnect} navigationOnly />)
    const tree = screen.getByRole('tree')
    fireEvent.keyDown(tree, { key: 'End' })
    expect(tree).toHaveAttribute('aria-activedescendant', 'session-s9')

    rerender(<SessionTree folders={[]} sessions={[sessions[0]]} onConnect={onConnect} navigationOnly />)

    expect(tree).toHaveAttribute('aria-activedescendant', 'session-s1')
    expect(screen.getByRole('treeitem', { name: 'web-01' })).toHaveAttribute('aria-selected', 'true')
    fireEvent.keyDown(tree, { key: 'Enter' })
    expect(onConnect).toHaveBeenCalledWith('s1')
  })

  it('runs folder and session context actions', async () => {
    const user = userEvent.setup()
    const onConnect = vi.fn()
    const onEditSession = vi.fn()
    const onDeleteSession = vi.fn()
    const onEditFolder = vi.fn()
    const onDeleteFolder = vi.fn()
    const onMoveToFolder = vi.fn()
    render(<SessionTree folders={folders} sessions={[sessions[0]]} onConnect={onConnect} onEditSession={onEditSession} onDeleteSession={onDeleteSession} onEditFolder={onEditFolder} onDeleteFolder={onDeleteFolder} onMoveToFolder={onMoveToFolder} revealAll />)

    const editButtons = screen.getAllByRole('button', { name: '编辑' })
    await user.click(editButtons[0])
    await user.click(editButtons.at(-1)!)
    expect(onEditFolder).toHaveBeenCalledWith(folders[0])
    expect(onEditSession).toHaveBeenCalledWith(sessions[0])

    await user.click(screen.getByRole('button', { name: '连接' }))
    await user.click(screen.getByRole('button', { name: '生产环境' }))
    const deleteButtons = screen.getAllByRole('button', { name: '删除' })
    await user.click(deleteButtons[0])
    await user.click(deleteButtons.at(-1)!)
    expect(onConnect).toHaveBeenCalledWith('s1')
    expect(onMoveToFolder).toHaveBeenCalledWith('s1', 'f1')
    expect(onDeleteFolder).toHaveBeenCalledWith('f1')
    expect(onDeleteSession).toHaveBeenCalledWith('s1')
  })

  it('creates a session inside the right-clicked folder', async () => {
    const user = userEvent.setup()
    const onCreateSessionInFolder = vi.fn()
    render(<SessionTree folders={folders} sessions={sessions} onConnect={vi.fn()} onCreateSessionInFolder={onCreateSessionInFolder} revealAll />)

    await user.click(screen.getAllByRole('button', { name: '新建会话' })[0])

    expect(onCreateSessionInFolder).toHaveBeenCalledWith('f1')
  })

  it('scrolls the active treeitem into view on keyboard navigation', () => {
    const scrollIntoView = vi.fn()
    const original = Element.prototype.scrollIntoView
    Element.prototype.scrollIntoView = scrollIntoView
    try {
      render(<SessionTree folders={[]} sessions={[sessions[0], { ...sessions[0], id: 's9', name: 'web-09' }]} onConnect={vi.fn()} navigationOnly />)
      const tree = screen.getByRole('tree')
      fireEvent.keyDown(tree, { key: 'ArrowDown' })
      expect(scrollIntoView).toHaveBeenCalled()
    } finally {
      Element.prototype.scrollIntoView = original
    }
  })


  it('swallows moveToFolder rejections from context actions', async () => {
    const user = userEvent.setup()
    const onMoveToFolder = vi.fn(async () => { throw new Error('move failed') })
    render(<SessionTree folders={folders} sessions={[sessions[0]]} onConnect={vi.fn()} onMoveToFolder={onMoveToFolder} revealAll />)
    await user.click(screen.getByRole('button', { name: '生产环境' }))
    expect(onMoveToFolder).toHaveBeenCalledWith('s1', 'f1')
  })
})
