import type { DragEvent, ReactNode } from 'react'
import type { Session } from '@/hooks/useSession'
import { t } from '@/i18n'
import { SESSION_DRAG_TYPE, isDragPayload, readDragPayload } from '@/lib/dragDrop'

interface Props {
  active: boolean
  sessions: Session[]
  onDragTargetChange: (target: string | null) => void
  onMoveToFolder?: (sessionId: string, folderId: string | null) => void | Promise<void>
  children: ReactNode
}

export function SessionRootDropZone(props: Props) {
  const handleDragOver = (event: DragEvent<HTMLDivElement>) => {
    if (!props.onMoveToFolder || !isDragPayload(event, SESSION_DRAG_TYPE)) return
    event.preventDefault()
    event.dataTransfer.dropEffect = 'move'
    props.onDragTargetChange('root')
  }
  const handleDragLeave = (event: DragEvent<HTMLDivElement>) => {
    if (event.relatedTarget instanceof Node && event.currentTarget.contains(event.relatedTarget)) return
    props.onDragTargetChange(null)
  }
  const handleDrop = (event: DragEvent<HTMLDivElement>) => {
    if (!props.onMoveToFolder || !isDragPayload(event, SESSION_DRAG_TYPE)) return
    event.preventDefault()
    props.onDragTargetChange(null)
    const sessionID = readDragPayload(event, SESSION_DRAG_TYPE)
    if (sessionID && props.sessions.find((session) => session.id === sessionID)?.folderId !== null) {
      void Promise.resolve(props.onMoveToFolder(sessionID, null)).catch(() => undefined)
    }
  }
  return <div role="group" aria-label={t('根目录')}
    className={`min-h-0 flex-1 overflow-y-auto rounded-xl transition-colors ${props.active ? 'bg-primary/5 ring-1 ring-primary/30' : ''}`}
    onDragOver={handleDragOver} onDragLeave={handleDragLeave} onDrop={handleDrop}>
    {props.children}
  </div>
}
