import { act, renderHook } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { useFileTransfer } from '@/hooks/useFileTransfer'
import { requestConfirm } from '@/lib/confirmDialog'
import { useAppStore } from '@/store/appStore'
import { __clearHandlers, __registerHandler } from '@/test/__mocks__/wails-runtime'

vi.mock('@/lib/confirmDialog', () => ({ requestConfirm: vi.fn(async () => true) }))

describe('useFileTransfer overwrite confirmation', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    __clearHandlers()
    vi.mocked(requestConfirm).mockReset().mockResolvedValue(true)
    useAppStore.setState({
      transfers: [], transferCenterOpen: false,
      tabs: [{ id: 'tab-1', title: 'server', type: 'terminal', terminalId: 'term-1', sessionId: 1 }],
    })
  })

  it('confirms a batch once and only overwrites conflicting files', async () => {
    const upload = vi.fn(async () => 'normal-task')
    const overwrite = vi.fn(async () => 'overwrite-task')
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.Upload', upload)
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.UploadWithOverwrite', overwrite)
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.ListDir', async () => [
      { name: 'a.txt', path: '/remote/a.txt', size: 1, is_dir: false, mod_time: '' },
    ])
    const { result } = renderHook(() => useFileTransfer(1))
    await act(async () => { await result.current.listFiles('/remote') })

    await act(async () => { await result.current.uploadMany(['/tmp/a.txt', '/tmp/b.txt'], '/remote') })

    expect(requestConfirm).toHaveBeenCalledOnce()
    expect(overwrite).toHaveBeenCalledWith(1, '/tmp/a.txt', '/remote/a.txt')
    expect(upload).toHaveBeenCalledWith(1, '/tmp/b.txt', '/remote/b.txt')
    expect(result.current.transfers).toHaveLength(2)
  })

  it('does not queue transfers when the overwrite prompt is cancelled', async () => {
    vi.mocked(requestConfirm).mockResolvedValueOnce(false)
    const upload = vi.fn(async () => 'task')
    const overwrite = vi.fn(async () => 'overwrite-task')
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.Upload', upload)
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.UploadWithOverwrite', overwrite)
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.ListDir', async () => [
      { name: 'a.txt', path: '/remote/a.txt', size: 1, is_dir: false, mod_time: '' },
    ])
    const { result } = renderHook(() => useFileTransfer(1))
    await act(async () => { await result.current.listFiles('/remote') })

    await act(async () => { await result.current.uploadMany(['/tmp/a.txt'], '/remote') })

    expect(upload).not.toHaveBeenCalled()
    expect(overwrite).not.toHaveBeenCalled()
    expect(result.current.transfers).toHaveLength(0)
  })

  it('rejects a same-name directory without asking to overwrite', async () => {
    const upload = vi.fn(async () => 'task')
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.Upload', upload)
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.ListDir', async () => [
      { name: 'a.txt', path: '/remote/a.txt', size: 0, is_dir: true, mod_time: '' },
    ])
    const { result } = renderHook(() => useFileTransfer(1))
    await act(async () => { await result.current.listFiles('/remote') })

    await expect(act(async () => { await result.current.uploadMany(['/tmp/a.txt'], '/remote') }))
      .rejects.toThrow('同名文件夹')

    expect(requestConfirm).not.toHaveBeenCalled()
    expect(upload).not.toHaveBeenCalled()
  })

  it('uses the overwrite binding for a direct conflicting upload', async () => {
    const overwrite = vi.fn(async () => 'overwrite-task')
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.UploadWithOverwrite', overwrite)
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.ListDir', async () => [
      { name: 'a.txt', path: '/remote/a.txt', size: 1, is_dir: false, mod_time: '' },
    ])
    const { result } = renderHook(() => useFileTransfer(1))
    await act(async () => { await result.current.listFiles('/remote') })

    await act(async () => { await result.current.upload('/tmp/a.txt', '/remote') })

    expect(overwrite).toHaveBeenCalledWith(1, '/tmp/a.txt', '/remote/a.txt')
  })
})
