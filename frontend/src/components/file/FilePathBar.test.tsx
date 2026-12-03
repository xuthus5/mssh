import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { FilePathBar } from '@/components/file/FilePathBar'

describe('FilePathBar', () => {
  it('renders an editable path by default and navigates on Enter', async () => {
    const user = userEvent.setup()
    const onNavigateTo = vi.fn()
    const view = render(<FilePathBar currentPath="/srv" onNavigateTo={onNavigateTo} />)

    expect(screen.queryByRole('button', { name: '编辑路径' })).not.toBeInTheDocument()
    const input = screen.getByRole('textbox', { name: '目录路径' })
    expect(input).toHaveValue('/srv')

    await user.clear(input)
    await user.type(input, '/var/./log/../logs/{Enter}')

    expect(onNavigateTo).toHaveBeenCalledWith('/var/logs')
    expect(input).toHaveValue('/var/logs')

    view.rerender(<FilePathBar currentPath="/var/logs" onNavigateTo={onNavigateTo} />)
    expect(screen.getByRole('textbox', { name: '目录路径' })).toHaveValue('/var/logs')
  })

  it('rejects empty and relative paths without navigating', async () => {
    const user = userEvent.setup()
    const onNavigateTo = vi.fn()
    render(<FilePathBar currentPath="/srv" onNavigateTo={onNavigateTo} />)

    const input = screen.getByRole('textbox', { name: '目录路径' })
    await user.clear(input)
    await user.keyboard('{Enter}')
    expect(screen.getByRole('alert')).toHaveTextContent('请输入目录路径')

    await user.type(input, 'var/log{Enter}')
    expect(screen.getByRole('alert')).toHaveTextContent('目录路径必须以 / 开头')
    expect(onNavigateTo).not.toHaveBeenCalled()
  })

  it('resets the draft with Escape and follows current path changes', async () => {
    const user = userEvent.setup()
    const onNavigateTo = vi.fn()
    const view = render(<FilePathBar currentPath="/srv" onNavigateTo={onNavigateTo} />)

    const input = screen.getByRole('textbox', { name: '目录路径' })
    await user.clear(input)
    await user.type(input, '/changed{Escape}')
    expect(input).toHaveValue('/srv')
    expect(onNavigateTo).not.toHaveBeenCalled()

    view.rerender(<FilePathBar currentPath="/var/logs" onNavigateTo={onNavigateTo} />)
    expect(input).toHaveValue('/var/logs')
  })
})
