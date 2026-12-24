export const SESSION_DRAG_TYPE = 'application/x-mssh-session'
export const MACRO_DRAG_TYPE = 'application/x-mssh-macro'

interface DragData {
  types?: readonly string[]
  getData?: (type: string) => string
  setData?: (type: string, value: string) => void
}

interface DragPayloadEvent {
  dataTransfer: DragData | null
}

export function setDragPayload(event: DragPayloadEvent, type: string, id: string) {
  event.dataTransfer?.setData?.(type, id)
}

export function readDragPayload(event: DragPayloadEvent, type: string): string {
  return event.dataTransfer?.getData?.(type)?.trim() ?? ''
}

export function isDragPayload(event: DragPayloadEvent, type: string): boolean {
  if (!event.dataTransfer) return false
  const types = event.dataTransfer.types
  if (types && Array.from(types).includes(type)) return true
  return (!types || types.length === 0) && readDragPayload(event, type) !== ''
}
