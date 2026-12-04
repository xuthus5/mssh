import { describe, expect, it } from 'vitest'
import type { FileInfo } from '@/hooks/useFileTransfer'
import { nextFileSortState, sortFileInfos } from '@/components/file/fileListViewSort'

const files: FileInfo[] = [
  { name: 'charlie.txt', path: '/charlie.txt', size: 20, modified: '2024-02-01 10:00:00', isDir: false },
  { name: 'alpha.txt', path: '/alpha.txt', size: 30, modified: '2024-03-01 10:00:00', isDir: false },
  { name: 'bravo.txt', path: '/bravo.txt', size: 10, modified: '2024-01-01 10:00:00', isDir: false },
  { name: 'zeta', path: '/zeta', size: 0, modified: '2024-04-01 10:00:00', isDir: true },
  { name: 'beta', path: '/beta', size: 0, modified: '2024-05-01 10:00:00', isDir: true },
]

describe('fileListViewSort', () => {
  it('toggles the current column and starts a new column ascending', () => {
    expect(nextFileSortState({ key: 'name', direction: 'asc' }, 'name')).toEqual({ key: 'name', direction: 'desc' })
    expect(nextFileSortState({ key: 'name', direction: 'desc' }, 'name')).toEqual({ key: 'name', direction: 'asc' })
    expect(nextFileSortState({ key: 'name', direction: 'desc' }, 'size')).toEqual({ key: 'size', direction: 'asc' })
  })

  it('keeps directories first and sorts names in both directions', () => {
    expect(sortFileInfos(files, { key: 'name', direction: 'asc' }).map((file) => file.name))
      .toEqual(['beta', 'zeta', 'alpha.txt', 'bravo.txt', 'charlie.txt'])
    expect(sortFileInfos(files, { key: 'name', direction: 'desc' }).map((file) => file.name))
      .toEqual(['zeta', 'beta', 'charlie.txt', 'bravo.txt', 'alpha.txt'])
  })

  it('sorts files by size in both directions without mutating input', () => {
    const original = files.map((file) => file.name)
    expect(sortFileInfos(files, { key: 'size', direction: 'asc' }).map((file) => file.name))
      .toEqual(['beta', 'zeta', 'bravo.txt', 'charlie.txt', 'alpha.txt'])
    expect(sortFileInfos(files, { key: 'size', direction: 'desc' }).map((file) => file.name))
      .toEqual(['zeta', 'beta', 'alpha.txt', 'charlie.txt', 'bravo.txt'])
    expect(files.map((file) => file.name)).toEqual(original)
  })

  it('sorts files by modified time in both directions', () => {
    expect(sortFileInfos(files, { key: 'modified', direction: 'asc' }).map((file) => file.name))
      .toEqual(['zeta', 'beta', 'bravo.txt', 'charlie.txt', 'alpha.txt'])
    expect(sortFileInfos(files, { key: 'modified', direction: 'desc' }).map((file) => file.name))
      .toEqual(['beta', 'zeta', 'alpha.txt', 'charlie.txt', 'bravo.txt'])
  })
})
