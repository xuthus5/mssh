import type { FileInfo } from '@/hooks/useFileTransfer'

export type FileSortKey = 'name' | 'size' | 'modified'
export type FileSortDirection = 'asc' | 'desc'

export interface FileSortState {
  key: FileSortKey
  direction: FileSortDirection
}

const nameCollator = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' })

export function nextFileSortState(current: FileSortState, key: FileSortKey): FileSortState {
  if (current.key !== key) return { key, direction: 'asc' }
  return { key, direction: current.direction === 'asc' ? 'desc' : 'asc' }
}

export function sortFileInfos(files: FileInfo[], sort: FileSortState): FileInfo[] {
  const direction = sort.direction === 'asc' ? 1 : -1
  return [...files].sort((left, right) => {
    if (left.isDir !== right.isDir) return left.isDir ? -1 : 1
    const primary = compareByKey(left, right, sort.key)
    if (primary !== 0) return primary * direction
    return compareNames(left, right) * direction
  })
}

function compareByKey(left: FileInfo, right: FileInfo, key: FileSortKey): number {
  if (key === 'size') return left.size - right.size
  if (key === 'modified') return left.modified.localeCompare(right.modified)
  return compareNames(left, right)
}

function compareNames(left: FileInfo, right: FileInfo): number {
  return nameCollator.compare(left.name, right.name) || left.path.localeCompare(right.path)
}
