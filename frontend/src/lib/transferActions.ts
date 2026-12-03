import { FileService } from '@/lib/wails'
import { useAppStore, type TransferJob } from '@/store/appStore'
import { registerStartedTransfer } from '@/store/eventBridge'

interface TransferRequest {
  sessionId: number
  sessionName: string
  sourcePath: string
  targetPath: string
  overwrite?: boolean
}

function fileName(path: string): string {
  return path.split(/[\\/]/).pop() ?? path
}

function queuedTransfer(id: string, direction: TransferJob['direction'], request: TransferRequest): TransferJob {
  return {
    id,
    fileName: fileName(request.sourcePath),
    direction,
    sessionId: request.sessionId,
    sessionName: request.sessionName,
    sourcePath: request.sourcePath,
    targetPath: request.targetPath,
    overwrite: request.overwrite,
    totalBytes: 0,
    transferredBytes: 0,
    speed: 0,
    eta: 0,
    status: 'queued',
    startedAt: Date.now(),
  }
}

async function startTransfer(direction: TransferJob['direction'], request: TransferRequest): Promise<TransferJob> {
  const id = direction === 'upload'
    ? request.overwrite
      ? await FileService.UploadWithOverwrite(request.sessionId, request.sourcePath, request.targetPath)
      : await FileService.Upload(request.sessionId, request.sourcePath, request.targetPath)
    : await FileService.Download(request.sessionId, request.sourcePath, request.targetPath)
  const transfer = queuedTransfer(id, direction, request)
  registerStartedTransfer(transfer)
  return transfer
}

export function startUpload(request: TransferRequest): Promise<TransferJob> {
  return startTransfer('upload', request)
}

export function startDownload(request: TransferRequest): Promise<TransferJob> {
  return startTransfer('download', request)
}

export function cancelTransfer(jobId: string): Promise<void> {
  return FileService.CancelTransfer(jobId)
}

export function revealTransfer(jobId: string): Promise<void> {
  return FileService.RevealTransfer(jobId)
}

export async function retryTransfer(transfer: TransferJob): Promise<TransferJob> {
  if (transfer.status === 'cancelled' || transfer.error === '会话已删除') {
    throw new Error('会话已删除，无法重试传输')
  }
  const request = {
    sessionId: transfer.sessionId, sessionName: transfer.sessionName,
    sourcePath: transfer.sourcePath, targetPath: transfer.targetPath, overwrite: transfer.overwrite,
  }
  const replacement = await startTransfer(transfer.direction, request)
  useAppStore.getState().removeTransfer(transfer.id)
  return replacement
}
