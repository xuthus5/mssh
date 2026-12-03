import { beforeEach, describe, expect, it, vi } from 'vitest'
import { requestConfirm } from '@/lib/confirmDialog'
import {
  confirmUploadOverwrite, directoryConflictError, findUploadConflicts, uploadTargetPath,
} from '@/lib/uploadConflict'

vi.mock('@/lib/confirmDialog', () => ({ requestConfirm: vi.fn(async () => true) }))

describe('upload conflicts', () => {
  beforeEach(() => {
    vi.mocked(requestConfirm).mockReset().mockResolvedValue(true)
  })

  it('builds remote targets for POSIX and Windows local paths', () => {
    expect(uploadTargetPath('/srv/', '/tmp/app.log')).toBe('/srv/app.log')
    expect(uploadTargetPath('/', 'C:\\tmp\\app.log')).toBe('/app.log')
  })

  it('separates file and directory conflicts while skipping missing targets', () => {
    const summary = findUploadConflicts(
      ['/tmp/app.log', '/tmp/assets', '/tmp/new.txt'], '/srv',
      [
        { name: 'app.log', path: '/srv/app.log', isDir: false },
        { name: 'assets', path: '/srv/assets', isDir: true },
      ],
    )

    expect(summary.files).toEqual([{ localPath: '/tmp/app.log', targetPath: '/srv/app.log', name: 'app.log' }])
    expect(summary.directories).toEqual([{ localPath: '/tmp/assets', targetPath: '/srv/assets', name: 'assets' }])
  })

  it('formats directory conflicts without overflowing the alert text', () => {
    const conflicts = Array.from({ length: 6 }, (_, index) => ({
      localPath: `/tmp/${index}.txt`, targetPath: `/srv/${index}.txt`, name: `${index}.txt`,
    }))

    expect(directoryConflictError(conflicts).message).toContain('等 6 个文件')
  })

  it('asks the user before overwriting existing files', async () => {
    const conflicts = [{ localPath: '/tmp/app.log', targetPath: '/srv/app.log', name: 'app.log' }]

    await expect(confirmUploadOverwrite(conflicts)).resolves.toBe(true)
    expect(requestConfirm).toHaveBeenCalledWith(expect.objectContaining({
      title: '上传冲突', confirmLabel: '覆盖', destructive: true,
    }))
  })
})
