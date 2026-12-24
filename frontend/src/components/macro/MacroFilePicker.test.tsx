import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Dialogs } from '@wailsio/runtime'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { MacroFilePicker } from '@/components/macro/MacroFilePicker'

describe('MacroFilePicker', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('chooses a file, accepts manual input, and clears the path', async () => {
    const openFile = vi.spyOn(Dialogs, 'OpenFile').mockResolvedValue(['/opt/mssh/deploy.sh'])
    const onChange = vi.fn()
    const user = userEvent.setup()
    const view = render(<MacroFilePicker value="" busy={false} onChange={onChange} />)

    await user.click(screen.getByRole('button', { name: '选择文件' }))
    expect(openFile).toHaveBeenCalledWith(expect.objectContaining({
      CanChooseFiles: true, CanChooseDirectories: false, AllowsMultipleSelection: false,
    }))
    expect(onChange).toHaveBeenCalledWith('/opt/mssh/deploy.sh')

    fireEvent.change(screen.getByLabelText('本地脚本文件'), { target: { value: '/manual/run.sh' } })
    expect(onChange).toHaveBeenLastCalledWith('/manual/run.sh')

    view.rerender(<MacroFilePicker value="/opt/mssh/deploy.sh" busy={false} onChange={onChange} />)
    await user.click(screen.getByRole('button', { name: '清除' }))
    expect(onChange).toHaveBeenLastCalledWith('')
  })

  it('ignores picker cancellation and reports real failures', async () => {
    const openFile = vi.spyOn(Dialogs, 'OpenFile')
      .mockRejectedValueOnce(new Error('Dialog.OpenFile failed: cancelled by user'))
      .mockRejectedValueOnce(new Error('picker unavailable'))
    const user = userEvent.setup()
    render(<MacroFilePicker value="" busy={false} onChange={vi.fn()} />)

    await user.click(screen.getByRole('button', { name: '选择文件' }))
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: '选择文件' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('选择宏文件失败: picker unavailable')
    expect(openFile).toHaveBeenCalledTimes(2)
  })

  it('disables file controls while busy', async () => {
    const openFile = vi.spyOn(Dialogs, 'OpenFile')
    render(<MacroFilePicker value="/opt/mssh/deploy.sh" busy onChange={vi.fn()} />)

    expect(screen.getByLabelText('本地脚本文件')).toBeDisabled()
    expect(screen.getByRole('button', { name: '选择文件' })).toBeDisabled()
    expect(screen.getByRole('button', { name: '清除' })).toBeDisabled()
    await waitFor(() => expect(openFile).not.toHaveBeenCalled())
  })
})
