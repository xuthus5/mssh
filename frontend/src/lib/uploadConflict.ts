import { t } from '@/i18n'
import { requestConfirm } from '@/lib/confirmDialog'

interface ExistingRemoteEntry {
  name: string
  path: string
  isDir: boolean
}

export interface UploadConflict {
  localPath: string
  targetPath: string
  name: string
}

export interface UploadConflictSummary {
  files: UploadConflict[]
  directories: UploadConflict[]
}

function uploadFileName(localPath: string): string {
  return localPath.split(/[\\/]/).pop() ?? localPath
}

export function uploadTargetPath(remotePath: string, localPath: string): string {
  return `${remotePath.replace(/\/$/, '')}/${uploadFileName(localPath)}`
}

export function findUploadConflicts(
  localPaths: string[], remotePath: string, existingEntries: ExistingRemoteEntry[],
): UploadConflictSummary {
  const byPath = new Map(existingEntries.map((entry) => [entry.path, entry]))
  const summary: UploadConflictSummary = { files: [], directories: [] }
  for (const localPath of localPaths) {
    const targetPath = uploadTargetPath(remotePath, localPath)
    const existing = byPath.get(targetPath)
    if (!existing) continue
    const conflict = { localPath, targetPath, name: existing.name }
    if (existing.isDir) summary.directories.push(conflict)
    else summary.files.push(conflict)
  }
  return summary
}

function conflictNames(conflicts: UploadConflict[]): string {
  const names = [...new Set(conflicts.map((conflict) => conflict.name))]
  if (names.length <= 5) return names.join('、')
  return `${names.slice(0, 5).join('、')} ${t('等 ${} 个文件', names.length)}`
}

export function directoryConflictError(conflicts: UploadConflict[]): Error {
  return new Error(t('目标目录中已存在同名文件夹：${}，无法覆盖。', conflictNames(conflicts)))
}

export async function confirmUploadOverwrite(conflicts: UploadConflict[]): Promise<boolean> {
  return requestConfirm({
    title: t('上传冲突'),
    description: t('目标目录中已存在同名文件：${}。覆盖后原文件内容将无法恢复，是否继续？', conflictNames(conflicts)),
    confirmLabel: t('覆盖'),
    cancelLabel: t('取消'),
    destructive: true,
  })
}
