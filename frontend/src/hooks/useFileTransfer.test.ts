import { describe, it, expect, beforeEach, vi } from 'vitest'
import { act, renderHook } from '@testing-library/react'
import { useFileTransfer } from '@/hooks/useFileTransfer'
import { __registerHandler, __clearHandlers } from '@/test/__mocks__/wails-runtime'
import { useAppStore, type TransferJob } from '@/store/appStore'
import { useToastStore } from '@/components/ui/toast'
import { logger } from '@/lib/logger'

const SESSION_ID = 1

describe('useFileTransfer', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    __clearHandlers()
    useToastStore.setState({ toasts: [] })
    useAppStore.setState({ transfers: [], transferCenterOpen: false, tabs: [{ id: 'tab-1', title: '生产服务器', type: 'terminal', terminalId: 'term-1', sessionId: SESSION_ID }] })
  })

  it('listFiles sets files from service', async () => {
    const files = [
      { name: 'readme.md', path: '/readme.md', size: 100, is_dir: false, mod_time: '2024-01-01', permissions: '-rw-r--r--', owner: '1000:1000' },
      { name: 'src', path: '/src', size: 0, is_dir: true, mod_time: '2024-01-01' },
    ]
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.ListDir', async () => files)

    const { result } = renderHook(() => useFileTransfer(SESSION_ID))
    await act(async () => { await result.current.listFiles('/') })

    expect(result.current.files).toHaveLength(2)
    expect(result.current.files[0].name).toBe('readme.md')
    expect(result.current.files[0].isDir).toBe(false)
    expect(result.current.files[0].permissions).toBe('-rw-r--r--')
    expect(result.current.files[0].owner).toBe('1000:1000')
    expect(result.current.files[1].name).toBe('src')
    expect(result.current.files[1].isDir).toBe(true)
    expect(result.current.currentPath).toBe('/')
  })

  it('loads a tree directory without changing the active path', async () => {
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.ListDir', async (_sessionID: number, path: string) => [
      { name: 'main.go', path: `${path}/main.go`, size: 100, is_dir: false, mod_time: '2026-07-19' },
    ])
    const { result } = renderHook(() => useFileTransfer(SESSION_ID))

    let files: Awaited<ReturnType<typeof result.current.loadDirectory>> = []
    await act(async () => { files = await result.current.loadDirectory('/src') })

    expect(files).toEqual([{ name: 'main.go', path: '/src/main.go', size: 100, isDir: false, modified: '2026-07-19', permissions: '', owner: '' }])
    expect(result.current.currentPath).toBe('/')
  })

  it('upload creates a transfer job', async () => {
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.Upload', async () => 'task-1')

    const { result } = renderHook(() => useFileTransfer(SESSION_ID))
    await act(async () => { await result.current.upload('/local/file.txt', '/remote/file.txt') })

    expect(result.current.transfers).toHaveLength(1)
    expect(result.current.transfers[0].direction).toBe('upload')
    expect(result.current.transfers[0].fileName).toBe('file.txt')
    expect(result.current.transfers[0]).toMatchObject({ sessionId: SESSION_ID, sessionName: '生产服务器', sourcePath: '/local/file.txt', targetPath: '/remote/file.txt/file.txt' })
    expect(useAppStore.getState().transferCenterOpen).toBe(true)
  })

  it('uploads every dropped file to the current remote directory', async () => {
    const uploads: string[] = []
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.Upload', async (_sessionID: number, localPath: string) => {
      uploads.push(localPath)
      return `task-${uploads.length}`
    })
    const { result } = renderHook(() => useFileTransfer(SESSION_ID))

    await act(async () => { await result.current.uploadMany(['/tmp/a.txt', '/tmp/b.txt'], '/remote') })

    expect(uploads).toEqual(['/tmp/a.txt', '/tmp/b.txt'])
    expect(result.current.transfers).toHaveLength(2)
  })

  it('download creates a transfer job', async () => {
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.Download', async () => 'task-2')

    const { result } = renderHook(() => useFileTransfer(SESSION_ID))
    await act(async () => { await result.current.download('/remote/file.txt', '/local/file.txt') })

    expect(result.current.transfers).toHaveLength(1)
    expect(result.current.transfers[0].direction).toBe('download')
    expect(result.current.transfers[0].fileName).toBe('file.txt')
    expect(result.current.transfers[0]).toMatchObject({ sourcePath: '/remote/file.txt', targetPath: '/local/file.txt' })
  })



  it('cancelTransfer requests cancellation and keeps terminal state visible', async () => {
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.Upload', async () => 'task-1')
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.CancelTransfer', async () => {})

    const { result } = renderHook(() => useFileTransfer(SESSION_ID))
    await act(async () => { await result.current.upload('/a', '/b') })
    expect(result.current.transfers).toHaveLength(1)

    await act(async () => { await result.current.cancelTransfer(result.current.transfers[0].id) })
    expect(result.current.transfers).toHaveLength(1)
    expect(result.current.transfers[0].status).toBe('queued')
  })

  it('deleteFile removes from list', async () => {
    const files = [
      { name: 'a.txt', path: '/a.txt', size: 10, is_dir: false, mod_time: '' },
      { name: 'b.txt', path: '/b.txt', size: 20, is_dir: false, mod_time: '' },
    ]
    let deleted = false
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.ListDir', async () => deleted ? [files[1]] : files)
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.Delete', async () => { deleted = true })

    const { result } = renderHook(() => useFileTransfer(SESSION_ID))
    await act(async () => { await result.current.listFiles('/') })
    expect(result.current.files).toHaveLength(2)

    await act(async () => { await result.current.deleteFile('/a.txt') })
    expect(result.current.files).toHaveLength(1)
    expect(result.current.files[0].name).toBe('b.txt')
  })

  it('navigateUp goes to parent directory', async () => {
    const paths: string[] = []
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.ListDir', async (_sid: number, path: string) => {
      paths.push(path)
      return []
    })

    const { result } = renderHook(() => useFileTransfer(SESSION_ID))
    await act(async () => { await result.current.listFiles('/home/user') })
    expect(result.current.currentPath).toBe('/home/user')

    await act(async () => { result.current.navigateUp() })
    expect(paths).toContain('/home')
  })

  it('navigates directly and ignores stale directory responses', async () => {
    let resolveSlow!: (files: never[]) => void
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.ListDir', async (_sid: number, path: string) => {
      if (path === '/slow') return new Promise<never[]>((resolve) => { resolveSlow = resolve })
      return [{ name: 'fast', path: '/fast/file', size: 1, is_dir: false, mod_time: '' }]
    })
    const { result } = renderHook(() => useFileTransfer(SESSION_ID))

    act(() => { result.current.navigateTo('/slow') })
    await act(async () => { await result.current.listFiles('/fast') })
    await act(async () => { resolveSlow([]) })

    expect(result.current.currentPath).toBe('/fast')
    expect(result.current.files[0].name).toBe('fast')
    expect(result.current.loading).toBe(false)
  })

  it('makeDir triggers listFiles on current path', async () => {
    const called: string[] = []
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.ListDir', async () => [])
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.Mkdir', async (_sid: number, p: string) => { called.push(p) })

    const { result } = renderHook(() => useFileTransfer(SESSION_ID))
    await act(async () => { await result.current.listFiles('/home') })
    await act(async () => { await result.current.makeDir('newdir') })

    expect(called).toContain('/home/newdir')
  })

  it('renames files and refreshes the current directory', async () => {
    const renames: unknown[][] = []
    const listed: string[] = []
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.ListDir', async (_sid: number, path: string) => {
      listed.push(path)
      return []
    })
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.Rename', async (...args: unknown[]) => {
      renames.push(args)
    })
    const { result } = renderHook(() => useFileTransfer(SESSION_ID))

    await act(async () => { await result.current.listFiles('/home') })
    await act(async () => { await result.current.renameFile('/home/old.txt', 'new.txt') })

    expect(renames).toEqual([[SESSION_ID, '/home/old.txt', 'new.txt']])
    expect(listed).toEqual(['/home', '/home'])
  })

  it('reports upload and download failures without creating transfers', async () => {
    const loggerError = vi.spyOn(logger, 'error').mockImplementation(() => {})
    useToastStore.setState({ toasts: [] })
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.Upload', async () => { throw new Error('upload denied') })
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.Download', async () => { throw new Error('download denied') })
    const { result } = renderHook(() => useFileTransfer(SESSION_ID))

    await expect(result.current.upload('/local/a.txt', '/remote')).rejects.toThrow('upload denied')
    await expect(result.current.download('/remote/b.txt', '/local/b.txt')).rejects.toThrow('download denied')

    expect(result.current.transfers).toHaveLength(0)
    expect(useToastStore.getState().toasts).toHaveLength(0)
    expect(loggerError).toHaveBeenCalledWith('upload error', expect.any(Error))
    expect(loggerError).toHaveBeenCalledWith('download error', expect.any(Error))
  })

  it('handles listFiles error gracefully', async () => {
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.ListDir', async () => { throw new Error('permission denied') })

    const { result } = renderHook(() => useFileTransfer(SESSION_ID))
    await act(async () => { await result.current.listFiles('/') })

    expect(result.current.files).toHaveLength(0)
  })

  it('dismisses the directory load error without changing the current path', async () => {
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.ListDir', async (_sid: number, path: string) => {
      if (path === '/missing') throw new Error('no such file or directory')
      return [{ name: 'home.txt', path: '/home/home.txt', size: 1, is_dir: false, mod_time: '' }]
    })
    const { result } = renderHook(() => useFileTransfer(SESSION_ID))
    await act(async () => { await result.current.listFiles('/home') })
    await act(async () => { await result.current.listFiles('/missing') })
    expect(result.current.error).toContain('no such file or directory')

    act(() => { result.current.dismissError() })

    expect(result.current.error).toBe('')
    expect(result.current.currentPath).toBe('/home')
  })

  it('keeps the current directory when a manual path does not exist', async () => {
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.ListDir', async (_sid: number, path: string) => {
      if (path === '/missing') throw new Error('no such file or directory')
      return [{ name: 'home.txt', path: '/home/home.txt', size: 1, is_dir: false, mod_time: '' }]
    })

    const { result } = renderHook(() => useFileTransfer(SESSION_ID))
    await act(async () => { await result.current.listFiles('/home') })
    await act(async () => { await result.current.listFiles('/missing') })

    expect(result.current.currentPath).toBe('/home')
    expect(result.current.files.map((file) => file.name)).toEqual(['home.txt'])
    expect(result.current.error).toContain('no such file or directory')
  })

  it('rethrows deleteFile failures without toast', async () => {
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.Delete', async () => {
      throw new Error('delete denied')
    })
    const { result } = renderHook(() => useFileTransfer(SESSION_ID))
    await expect(act(async () => { await result.current.deleteFile('/a.txt') })).rejects.toThrow('delete denied')
    expect(useToastStore.getState().toasts.some((item) => item.message.includes('delete denied'))).toBe(false)
  })

  it('sets panel error for listFiles failures without toast', async () => {
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.ListDir', async () => {
      throw new Error('list denied')
    })
    const { result } = renderHook(() => useFileTransfer(SESSION_ID))
    await act(async () => { await result.current.listFiles('/') })
    expect(result.current.error).toContain('list denied')
    expect(useToastStore.getState().toasts.some((item) => item.message.includes('list denied'))).toBe(false)
  })

  it('keeps mutation success free of list reload toast', async () => {
    useToastStore.setState({ toasts: [] })
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.Mkdir', async () => undefined)
    let listed = 0
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.ListDir', async () => {
      listed += 1
      if (listed > 1) throw new Error('reload boom')
      return []
    })
    const { result } = renderHook(() => useFileTransfer(SESSION_ID))
    await act(async () => { await result.current.listFiles('/home') })
    useToastStore.setState({ toasts: [] })
    await act(async () => { await result.current.makeDir('logs') })
    await act(async () => { await Promise.resolve() })
    expect(listed).toBeGreaterThan(1)
    expect(useToastStore.getState().toasts.some((item) => item.message.includes('reload boom') || item.message.includes('加载文件列表失败'))).toBe(false)
  })

  it('reloads the directory an upload landed in once the job completes', async () => {
    const listed: string[] = []
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.ListDir', async (_sessionID: number, path: string) => {
      listed.push(path)
      return []
    })
    const { result } = renderHook(() => useFileTransfer(SESSION_ID))
    await act(async () => { await result.current.listFiles('/srv') })
    expect(listed).toEqual(['/srv'])

    await act(async () => { useAppStore.setState({ transfers: [completedUpload('task-1', '/srv/app.log')] }) })
    expect(listed).toEqual(['/srv', '/srv'])

    // An upload into a directory this panel does not show must not reload it.
    await act(async () => { useAppStore.setState({ transfers: [completedUpload('task-2', '/elsewhere/app.log')] }) })
    expect(listed).toEqual(['/srv', '/srv'])
  })

  it('ignores a directory response from the previous session', async () => {
    const oldDirectory = deferred<Array<{ name: string; path: string; size: number; is_dir: boolean; mod_time: string }>>()
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.ListDir', async (sessionID: number) => {
      if (sessionID === SESSION_ID) return oldDirectory.promise
      return []
    })
    const view = renderHook(({ sessionID }) => useFileTransfer(sessionID), {
      initialProps: { sessionID: SESSION_ID },
    })
    let oldLoad!: Promise<void>
    act(() => { oldLoad = view.result.current.listFiles('/old') })

    view.rerender({ sessionID: SESSION_ID + 1 })
    await act(async () => {
      oldDirectory.resolve([{ name: 'stale.txt', path: '/old/stale.txt', size: 1, is_dir: false, mod_time: '' }])
      await oldLoad
    })

    expect(view.result.current.files).toEqual([])
    expect(view.result.current.currentPath).toBe('/')
  })

  it('does not let an old-session mutation overwrite the new session listing', async () => {
    const deletion = deferred<void>()
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.ListDir', async (sessionID: number) => sessionID === SESSION_ID
      ? [{ name: 'old.txt', path: '/shared.txt', size: 1, is_dir: false, mod_time: '' }]
      : [{ name: 'new.txt', path: '/shared.txt', size: 2, is_dir: false, mod_time: '' }])
    __registerHandler('github.com/xuthus5/mssh/internal/service.FileService.Delete', async () => deletion.promise)
    const view = renderHook(({ sessionID }) => useFileTransfer(sessionID), {
      initialProps: { sessionID: SESSION_ID },
    })
    await act(async () => { await view.result.current.listFiles('/') })
    const deleteFromOldSession = view.result.current.deleteFile
    let oldDelete!: Promise<void>
    act(() => { oldDelete = deleteFromOldSession('/shared.txt') })

    view.rerender({ sessionID: SESSION_ID + 1 })
    await act(async () => { await view.result.current.listFiles('/') })
    await act(async () => { deletion.resolve(); await oldDelete; await Promise.resolve() })

    expect(view.result.current.files.map((file) => file.name)).toEqual(['new.txt'])
  })
})

function deferred<T>() {
  let resolve!: (value: T) => void
  const promise = new Promise<T>((resolvePromise) => { resolve = resolvePromise })
  return { promise, resolve }
}

function completedUpload(id: string, targetPath: string): TransferJob {
  return {
    id, fileName: 'app.log', direction: 'upload', sessionId: SESSION_ID, sessionName: '生产服务器',
    sourcePath: '/tmp/app.log', targetPath, totalBytes: 1, transferredBytes: 1,
    speed: 0, eta: 0, status: 'completed', startedAt: Date.now(),
  }
}
