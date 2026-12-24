import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const catalogMocks = vi.hoisted(() => ({
  list: vi.fn(),
  listGroups: vi.fn(),
  create: vi.fn(),
  update: vi.fn(),
  remove: vi.fn(),
  createGroup: vi.fn(),
  updateGroup: vi.fn(),
  removeGroup: vi.fn(),
  execute: vi.fn(),
  executeByID: vi.fn(),
  confirm: vi.fn(),
}))

vi.mock('@/lib/wails', () => ({
  MacroService: {
    List: catalogMocks.list,
    ListGroups: catalogMocks.listGroups,
    Create: catalogMocks.create,
    Update: catalogMocks.update,
    Delete: catalogMocks.remove,
    CreateGroup: catalogMocks.createGroup,
    UpdateGroup: catalogMocks.updateGroup,
    DeleteGroup: catalogMocks.removeGroup,
    ExecuteByID: catalogMocks.executeByID,
  },
}))
vi.mock('@/lib/executeMacro', () => ({ executeMacroOnActiveTerminal: catalogMocks.execute }))
vi.mock('@/lib/confirmDialog', () => ({ requestConfirm: catalogMocks.confirm }))

import { MacroCatalogPanel } from '@/components/macro/MacroCatalogPanel'
import { MACRO_DRAG_TYPE } from '@/lib/dragDrop'
import { resetMacroMutationCoordinator } from '@/lib/macroMutationCoordinator'

const defaultGroup = { id: 1, name: '默认分组', is_default: true, sort_order: 0, created_at: '', updated_at: '' }
const releaseGroup = { id: 2, name: '发布流程', is_default: false, sort_order: 1, created_at: '', updated_at: '' }
const macros = [
  { id: 10, name: 'Inspect', shortcut: 'Ctrl+I', command: 'echo one\necho two', file_path: '', group_id: 1, delay_ms: 0, sort_order: 0 },
  { id: 11, name: 'Deploy', shortcut: '', command: 'deploy --prod', file_path: '', group_id: 2, delay_ms: 0, sort_order: 1 },
]

function renderPanel() {
  return render(<MacroCatalogPanel title="宏" sourceLabel="macro-test" requireTerminalSurface />)
}

async function selectGroup(user: ReturnType<typeof userEvent.setup>, name: string) {
  await user.click(screen.getByRole('combobox', { name: '分组' }))
  await user.click(await screen.findByRole('option', { name }))
}

describe('MacroCatalogPanel', () => {
  beforeEach(() => {
    resetMacroMutationCoordinator()
    for (const mock of Object.values(catalogMocks)) mock.mockReset()
    catalogMocks.listGroups.mockResolvedValue([defaultGroup, releaseGroup])
    catalogMocks.list.mockResolvedValue(macros)
    catalogMocks.create.mockResolvedValue({})
    catalogMocks.update.mockResolvedValue(undefined)
    catalogMocks.remove.mockResolvedValue(undefined)
    catalogMocks.createGroup.mockResolvedValue({})
    catalogMocks.updateGroup.mockResolvedValue(undefined)
    catalogMocks.removeGroup.mockResolvedValue(undefined)
    catalogMocks.execute.mockResolvedValue(undefined)
    catalogMocks.executeByID.mockResolvedValue(undefined)
    catalogMocks.confirm.mockResolvedValue(true)
  })

  it('shows groups as an expandable tree and executes multiline macros', async () => {
    const user = userEvent.setup()
    renderPanel()

    expect(await screen.findByText('Inspect')).toBeInTheDocument()
    expect(screen.getByText('2 行')).toBeInTheDocument()
    expect(screen.queryByText('Deploy')).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '编辑分组 默认分组' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '删除分组 默认分组' })).not.toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: '展开宏分组 发布流程' }))
    expect(screen.getByText('Deploy')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: '收起宏分组 发布流程' }))
    expect(screen.queryByText('Deploy')).not.toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: '执行宏 Inspect' }))
    expect(catalogMocks.execute).toHaveBeenCalledWith('echo one\necho two', { requireTerminalSurface: true })
  })

  it('moves a macro to another group when dropped on its header', async () => {
    const user = userEvent.setup()
    renderPanel()
    const macro = await screen.findByRole('treeitem', { name: 'Inspect' })
    const target = screen.getByRole('treeitem', { name: '宏分组 发布流程' })
    const store = new Map<string, string>()
    const dataTransfer = {
      types: [] as string[],
      setData: vi.fn((type: string, value: string) => { store.set(type, value); dataTransfer.types = [...store.keys()] }),
      getData: vi.fn((type: string) => store.get(type) ?? ''),
    }

    fireEvent.dragStart(macro, { dataTransfer })
    fireEvent.dragOver(target, { dataTransfer })
    expect(dataTransfer.getData(MACRO_DRAG_TYPE)).toBe('10')
    expect(dataTransfer.getData('text/plain')).toBe('echo one\necho two')
    expect(target).toHaveClass('ring-primary/40')
    fireEvent.drop(target, { dataTransfer })

    await waitFor(() => expect(catalogMocks.update).toHaveBeenCalledWith({
      id: 10, name: 'Inspect', command: 'echo one\necho two', file_path: '', shortcut: 'Ctrl+I',
      group_id: 2, delay_ms: 0, sort_order: 0,
    }))
    expect(catalogMocks.listGroups).toHaveBeenCalledTimes(2)
  })

  it('creates and edits multiline macros with group selection', async () => {
    const user = userEvent.setup()
    renderPanel()
    await screen.findByText('Inspect')

    await user.click(screen.getByRole('button', { name: '添加宏' }))
    await user.click(screen.getByRole('button', { name: '创建' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('宏名称不能为空')

    await user.type(screen.getByLabelText('名称'), '  Multi  ')
    await user.type(screen.getByLabelText('快捷键 (可选)'), ' Ctrl+K ')
    fireEvent.change(screen.getByLabelText('命令'), { target: { value: '  echo one\r\necho two  ' } })
    await selectGroup(user, '发布流程')
    await user.click(screen.getByRole('button', { name: '创建' }))
    await waitFor(() => expect(catalogMocks.create).toHaveBeenCalledWith({
      id: 0, name: 'Multi', command: '  echo one\necho two  ', file_path: '', shortcut: 'Ctrl+K',
      group_id: 2, delay_ms: 0, sort_order: 0,
    }))

    await user.click(screen.getByRole('button', { name: '编辑宏 Inspect' }))
    const dialog = await screen.findByRole('dialog')
    await user.clear(within(dialog).getByLabelText('名称'))
    await user.type(within(dialog).getByLabelText('名称'), 'Inspect prod')
    fireEvent.change(within(dialog).getByLabelText('命令'), { target: { value: 'echo updated\r\necho done' } })
    await selectGroup(user, '发布流程')
    await user.click(within(dialog).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(catalogMocks.update).toHaveBeenCalledWith({
      id: 10, name: 'Inspect prod', command: 'echo updated\necho done', file_path: '', shortcut: 'Ctrl+I',
      group_id: 2, delay_ms: 0, sort_order: 0,
    }))
  })

  it('creates, displays, executes, and clears local file macros', async () => {
    catalogMocks.list.mockResolvedValue([
      ...macros,
      { id: 12, name: 'Script', shortcut: '', command: '', file_path: '/opt/mssh/deploy.sh', group_id: 1, delay_ms: 0, sort_order: 2 },
    ])
    const user = userEvent.setup()
    renderPanel()

    expect(await screen.findByText('Script')).toBeInTheDocument()
    expect(screen.getAllByText('文件').length).toBeGreaterThan(0)
    expect(screen.getByTitle('/opt/mssh/deploy.sh')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: '执行宏 Script' }))
    expect(catalogMocks.execute).toHaveBeenCalledWith(expect.objectContaining({
      id: '12', filePath: '/opt/mssh/deploy.sh', command: '',
    }), { requireTerminalSurface: true })

    await user.click(screen.getByRole('button', { name: '添加宏' }))
    await user.type(screen.getByLabelText('名称'), 'Local script')
    await user.type(screen.getByLabelText('本地脚本文件'), '/opt/mssh/task.sh')
    await user.click(screen.getByRole('button', { name: '创建' }))
    await waitFor(() => expect(catalogMocks.create).toHaveBeenCalledWith(expect.objectContaining({
      name: 'Local script', command: '', file_path: '/opt/mssh/task.sh',
    })))

    await user.click(screen.getByRole('button', { name: '编辑宏 Script' }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByLabelText('本地脚本文件')).toHaveValue('/opt/mssh/deploy.sh')
    await user.click(within(dialog).getByRole('button', { name: '清除' }))
    expect(within(dialog).getByLabelText('本地脚本文件')).toHaveValue('')
  })

  it('creates, edits, and deletes custom groups while protecting the default group', async () => {
    const user = userEvent.setup()
    renderPanel()
    await screen.findByText('Inspect')

    await user.click(screen.getByRole('button', { name: '新建宏分组' }))
    await user.click(screen.getByRole('button', { name: '创建' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('分组名称不能为空')
    await user.type(screen.getByLabelText('分组名称'), '运维')
    await user.click(screen.getByRole('button', { name: '创建' }))
    await waitFor(() => expect(catalogMocks.createGroup).toHaveBeenCalledWith({ id: 0, name: '运维', sort_order: 0 }))

    await user.click(screen.getByRole('button', { name: '编辑分组 发布流程' }))
    const editDialog = await screen.findByRole('dialog')
    await user.clear(within(editDialog).getByLabelText('分组名称'))
    await user.type(within(editDialog).getByLabelText('分组名称'), '发布上线')
    await user.click(within(editDialog).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(catalogMocks.updateGroup).toHaveBeenCalledWith({ id: 2, name: '发布上线', sort_order: 1 }))

    await user.click(screen.getByRole('button', { name: '删除分组 发布流程' }))
    await waitFor(() => expect(catalogMocks.confirm).toHaveBeenCalledWith(expect.objectContaining({
      description: expect.stringContaining('1 个宏将移入默认分组'),
    })))
    expect(catalogMocks.removeGroup).toHaveBeenCalledWith(2)
  })

  it('surfaces loading and execution failures and supports retry', async () => {
    catalogMocks.list.mockRejectedValueOnce(new Error('catalog offline')).mockResolvedValue(macros)
    catalogMocks.execute.mockRejectedValueOnce(new Error('terminal rejected'))
    const user = userEvent.setup()
    renderPanel()

    expect(await screen.findByText('宏加载失败: catalog offline')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: '重试' }))
    expect(await screen.findByText('Inspect')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: '执行宏 Inspect' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('执行宏失败: terminal rejected')
  })

  it('does not delete a macro when confirmation is canceled', async () => {
    catalogMocks.confirm.mockResolvedValueOnce(false)
    const user = userEvent.setup()
    renderPanel()

    await user.click(await screen.findByRole('button', { name: '删除 Inspect' }))
    expect(catalogMocks.confirm).toHaveBeenCalledOnce()
    expect(catalogMocks.remove).not.toHaveBeenCalled()
  })
})
