import { useCallback, useEffect, useRef, useState } from 'react'
import { logger } from '@/lib/logger'
import { cancelTransfer as cancelTransferAction, startDownload, startUpload } from '@/lib/transferActions'
import { FileService } from '@/lib/wails'
import { useAppStore, type TransferJob } from '@/store/appStore'
import type { FileEntry } from '../../bindings/github.com/xuthus5/mssh/internal/ssh/models'
import { t } from '@/i18n'
import {
  fileMutationScopesConflict,
  isFileMutationBlocked,
  normalizeRemotePath,
  parentRemotePath,
  useFileMutationState,
  type FileCatalogChange,
} from '@/lib/fileMutationCoordinator'
import { isOperationBusyError, OperationBusyError } from '@/lib/operationBusyError'
import { useFileCatalogSync } from '@/hooks/useFileCatalogSync'
import { uploadFileBatch } from '@/hooks/fileTransferBatch'
import { mutationScope, useFileMutations } from '@/hooks/fileTransferMutations'
import {
  confirmUploadOverwrite, directoryConflictError, findUploadConflicts, uploadTargetPath,
} from '@/lib/uploadConflict'


export type { TransferJob } from '@/store/appStore'

export interface FileInfo {
  name: string
  path: string
  size: number
  modified: string
  isDir: boolean
  permissions?: string
  owner?: string
}

function mapFileEntry(file: FileEntry): FileInfo {
  return {
    name: file.name,
    path: file.path,
    size: file.size,
    modified: file.mod_time,
    isDir: file.is_dir,
    permissions: file.permissions ?? '',
    owner: file.owner ?? '',
  }
}

async function loadRemoteDirectory(sessionId: number, path: string): Promise<FileInfo[]> {
  return (await FileService.ListDir(sessionId, path) ?? []).map(mapFileEntry)
}

function useFileLifecycle(sessionId: number) {
  const lifecycle = useRef(0)
  const activeSession = useRef(sessionId)
  activeSession.current = sessionId
  useEffect(() => () => { lifecycle.current++ }, [])
  return useCallback(() => {
    const token = lifecycle.current
    return () => lifecycle.current === token && activeSession.current === sessionId
  }, [sessionId])
}

function useFileListing(sessionId: number, captureLifecycle: () => () => boolean) {
  const [files, setFiles] = useState<FileInfo[]>([])
  const [currentPath, setCurrentPath] = useState('/')
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const requestID = useRef(0)
  useEffect(() => {
    requestID.current++
    setFiles([])
    setCurrentPath('/')
    setLoading(false)
    setError('')
  }, [sessionId])
  const listFiles = useCallback(async (path: string, options?: { silent?: boolean }) => {
    const isActive = captureLifecycle()
    if (!isActive()) return
    const normalizedPath = normalizeRemotePath(path)
    setLoading(true)
    if (!options?.silent) setError('')
    const currentRequest = ++requestID.current
    try {
      const result = await loadRemoteDirectory(sessionId, normalizedPath)
      if (!isActive() || currentRequest !== requestID.current) return
      setFiles(result)
      setCurrentPath(normalizedPath)
      if (options?.silent) setError('')
    } catch (listError) {
      logger.error('listFiles error', listError)
      if (isActive() && currentRequest === requestID.current) {
        const message = listError instanceof Error ? listError.message : String(listError)
        // Post-mutation reloads stay silent so successful delete/rename/mkdir is not rebranded.
        if (!options?.silent) {
          setError(message)
        }
      }
    } finally {
      if (isActive() && currentRequest === requestID.current) setLoading(false)
    }
  }, [captureLifecycle, sessionId])
  const navigateTo = useCallback((path: string) => { void listFiles(path) }, [listFiles])
  const navigateUp = useCallback(() => {
    void listFiles(parentRemotePath(currentPath))
  }, [currentPath, listFiles])
  const dismissError = useCallback(() => setError(''), [])
  return { files, setFiles, currentPath, loading, error, dismissError, listFiles, navigateTo, navigateUp }
}

interface TransferCommandOptions {
  sessionId: number
  sessionName: string
  captureLifecycle: () => () => boolean
  files: FileInfo[]
}

interface QueueUploadOptions {
  sessionId: number
  sessionName: string
  captureLifecycle: () => () => boolean
  localPath: string
  remotePath: string
  overwrite: boolean
}

async function queueUpload(options: QueueUploadOptions): Promise<void> {
  const { sessionId, sessionName, captureLifecycle, localPath, remotePath, overwrite } = options
  try {
    if (!captureLifecycle()()) throw new Error(t('会话已切换'))
    if (isFileMutationBlocked({ sessionID: sessionId, directoryPath: remotePath })) {
      throw new OperationBusyError(t('文件操作正在进行'))
    }
    await startUpload({
      sessionId, sessionName, sourcePath: localPath,
      targetPath: uploadTargetPath(remotePath, localPath), overwrite,
    })
  } catch (error) {
    if (!isOperationBusyError(error)) logger.error('upload error', error)
    throw error
  }
}

function useTransferCommands({ sessionId, sessionName, captureLifecycle, files }: TransferCommandOptions) {
  const queue = useCallback(async (localPath: string, remotePath: string, overwrite: boolean) => {
    await queueUpload({ sessionId, sessionName, captureLifecycle, localPath, remotePath, overwrite })
  }, [captureLifecycle, sessionId, sessionName])
  const upload = useCallback(async (localPath: string, remotePath: string) => {
    const conflicts = findUploadConflicts([localPath], remotePath, files)
    if (conflicts.directories.length > 0) throw directoryConflictError(conflicts.directories)
    if (conflicts.files.length > 0 && !await confirmUploadOverwrite(conflicts.files)) return
    await queue(localPath, remotePath, conflicts.files.length > 0)
  }, [files, queue])
  const uploadMany = useCallback(async (localPaths: string[], remotePath: string) => {
    const conflicts = findUploadConflicts(localPaths, remotePath, files)
    if (conflicts.directories.length > 0) throw directoryConflictError(conflicts.directories)
    if (conflicts.files.length > 0 && !await confirmUploadOverwrite(conflicts.files)) return
    const overwritePaths = new Set(conflicts.files.map((conflict) => conflict.localPath))
    await uploadFileBatch(localPaths, remotePath, (localPath, remoteDirectory) => (
      queue(localPath, remoteDirectory, overwritePaths.has(localPath))
    ))
  }, [files, queue])
  const download = useCallback(async (remotePath: string, localPath: string) => {
    try {
      if (!captureLifecycle()()) throw new Error(t('会话已切换'))
      if (isFileMutationBlocked(mutationScope(sessionId, remotePath))) {
        throw new OperationBusyError(t('文件操作正在进行'))
      }
      await startDownload({ sessionId, sessionName, sourcePath: remotePath, targetPath: localPath })
    } catch (error) {
      if (!isOperationBusyError(error)) logger.error('download error', error)
      // File panel / caller owns transfer start failures.
      throw error
    }
  }, [captureLifecycle, sessionId, sessionName])
  return { upload, uploadMany, download }
}

/**
 * Uploads run as background jobs, so the directory they landed in only refreshes
 * when the job reports completion. The catalog change reloads the visible directory
 * silently and invalidates it for panels that show it later.
 */
function useCompletedUploadRefresh(options: {
  transfers: TransferJob[]
  sessionId: number
  source: symbol
  applyCatalogChange: (change: FileCatalogChange) => void
}) {
  const refreshed = useRef(new Set<string>())
  const { transfers, sessionId, source, applyCatalogChange } = options
  useEffect(() => {
    const completed = transfers.filter((job) => job.sessionId === sessionId && job.direction === 'upload'
      && job.status === 'completed' && !refreshed.current.has(job.id))
    if (completed.length === 0) return
    for (const job of completed) refreshed.current.add(job.id)
    applyCatalogChange({
      sessionID: sessionId,
      source,
      directories: [...new Set(completed.map((job) => parentRemotePath(job.targetPath)))],
    })
  }, [applyCatalogChange, sessionId, source, transfers])
}

function useCancelTransfer() {
  return useCallback(async (jobId: string) => {
    try {
      await cancelTransferAction(jobId)
    } catch (error) {
      logger.error('cancelTransfer error', error)
      // TransferCenter owns cancel failures via Sheet banner.
      throw error
    }
  }, [])
}

export function useFileTransfer(sessionId: number) {
  const transfers = useAppStore((state) => state.transfers)
  const sessionName = useAppStore((state) => state.tabs
    .find((tab) => tab.type === 'terminal' && tab.sessionId === sessionId)?.title ?? t('会话 #${}', sessionId))
  const captureLifecycle = useFileLifecycle(sessionId)
  const listing = useFileListing(sessionId, captureLifecycle)
  const catalog = useFileCatalogSync(sessionId, listing.currentPath, listing.listFiles)
  const commands = useTransferCommands({ sessionId, sessionName, captureLifecycle, files: listing.files })
  const mutationOptions = {
    sessionId, currentPath: listing.currentPath, listFiles: listing.listFiles,
    setFiles: listing.setFiles, captureLifecycle, ...catalog,
  }
  const mutations = useFileMutations(mutationOptions)
  useCompletedUploadRefresh({ transfers, sessionId, source: catalog.source, applyCatalogChange: catalog.applyCatalogChange })
  const activeLeases = useFileMutationState((state) => state.activeLeases)
  const directoryMutationBusy = activeLeases.some((active) => fileMutationScopesConflict(active, {
    sessionID: sessionId, directoryPath: listing.currentPath,
  }))
  const isMutationBusy = useCallback((path: string, isDir = false) => activeLeases.some((active) => (
    fileMutationScopesConflict(active, mutationScope(sessionId, path, isDir))
  )), [activeLeases, sessionId])
  const cancelTransfer = useCancelTransfer()
  const loadDirectory = useCallback(async (path: string) => {
    const isActive = captureLifecycle()
    const result = await loadRemoteDirectory(sessionId, normalizeRemotePath(path))
    return isActive() ? result : []
  }, [captureLifecycle, sessionId])
  return {
    files: listing.files, currentPath: listing.currentPath, transfers, loading: listing.loading, error: listing.error,
    dismissError: listing.dismissError,
    listFiles: listing.listFiles, navigateTo: listing.navigateTo, navigateUp: listing.navigateUp,
    loadDirectory, catalogRevision: catalog.catalogRevision, externalCatalogRevision: catalog.externalCatalogRevision,
    directoryMutationBusy, isMutationBusy,
    ...commands, ...mutations, cancelTransfer,
  }
}
