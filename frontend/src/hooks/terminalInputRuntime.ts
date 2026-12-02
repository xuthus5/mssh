import type { Terminal } from '@xterm/xterm'
import type { RefObject } from 'react'
import { recordCommand } from '@/lib/commandHistory'
import { terminalTrace } from '@/lib/terminalTrace'
import { TerminalCommandCapture } from '@/lib/terminalCommandCapture'
import type { AppState } from '@/store/appStore'

/** Keep interactive input responsive while coalescing rapid key events. */
export const TERMINAL_INPUT_BATCH_DELAY_MS = 8
export const TERMINAL_INPUT_BATCH_MAX_LENGTH = 16 * 1024
// Keep the JSON frame below the 1 MiB WebSocket limit even when every byte is
// escaped as a six-byte JSON control sequence.
export const TERMINAL_INPUT_MAX_FRAME_BYTES = 128 * 1024

const immediateInputPattern = /[\r\n\u0003\u0004\u001a\u001b]/

function utf8ByteLength(character: string): number {
  const codePoint = character.codePointAt(0)
  if (codePoint === undefined) return 0
  if (codePoint <= 0x7f) return 1
  if (codePoint <= 0x7ff) return 2
  if (codePoint <= 0xffff) return 3
  return 4
}

export function splitTerminalInputFrames(data: string): string[] {
  if (!data) return []
  const frames: string[] = []
  let frameStart = 0
  let frameBytes = 0
  let index = 0
  for (const character of data) {
    const characterBytes = utf8ByteLength(character)
    if (frameBytes > 0 && frameBytes + characterBytes > TERMINAL_INPUT_MAX_FRAME_BYTES) {
      frames.push(data.slice(frameStart, index))
      frameStart = index
      frameBytes = 0
    }
    frameBytes += characterBytes
    index += character.length
  }
  frames.push(data.slice(frameStart))
  return frames
}

export interface TerminalInputBatcher {
  write(data: string): void
  flush(): void
  dispose(): void
}

type TerminalInputSend = (data: string) => void | Promise<unknown>

function createSequentialInputSender(send: TerminalInputSend): (frames: string[]) => void {
  const queue: string[] = []
  let sending = false
  const pump = () => {
    if (sending) return
    while (queue.length > 0) {
      const frame = queue.shift()
      if (frame === undefined) return
      sending = true
      let result: void | Promise<unknown>
      try {
        result = send(frame)
      } catch {
        // The caller reports failures; xterm input handlers must never throw.
        sending = false
        continue
      }
      if (result === undefined) {
        sending = false
        continue
      }
      const finish = () => {
        sending = false
        pump()
      }
      void Promise.resolve(result).then(finish, finish)
      return
    }
  }
  return (frames) => {
    queue.push(...frames)
    pump()
  }
}

export function createTerminalInputBatcher(
  send: TerminalInputSend,
  delayMs = TERMINAL_INPUT_BATCH_DELAY_MS,
): TerminalInputBatcher {
  let pending = ''
  let timer: number | null = null
  const sendFrames = createSequentialInputSender(send)

  const clearTimer = () => {
    if (timer === null) return
    window.clearTimeout(timer)
    timer = null
  }

  const flush = () => {
    clearTimer()
    if (!pending) return
    const data = pending
    pending = ''
    sendFrames(splitTerminalInputFrames(data))
  }

  const write = (data: string) => {
    if (!data) return
    pending += data
    if (pending.length >= TERMINAL_INPUT_BATCH_MAX_LENGTH || immediateInputPattern.test(data)) {
      flush()
      return
    }
    if (timer === null) timer = window.setTimeout(flush, delayMs)
  }

  return {
    write,
    flush,
    dispose: () => {
      flush()
      clearTimer()
    },
  }
}

export interface TerminalInputRefs {
  terminalIDRef: RefObject<string>
  storeRef: RefObject<AppState>
}

/** Local-shell history buckets: -(2_000_000 + terminalInstance). Serial uses -serialPortId. */
export const LOCAL_HISTORY_BUCKET_BASE = 2_000_000

export function localHistoryBucket(terminalInstance?: number): number {
  const instance = terminalInstance && terminalInstance > 0 ? terminalInstance : 1
  return -(LOCAL_HISTORY_BUCKET_BASE + instance)
}

/** Resolve history bucket id: SSH sessions use real ids; serial uses negative serialPortId. */
export function resolveSessionId(refs: TerminalInputRefs): number | null {
  const terminalID = refs.terminalIDRef.current
  const tab = refs.storeRef.current.tabs.find((item) => item.type === 'terminal'
    && (item.terminalId === terminalID || item.splitPaneIDs?.includes(terminalID)))
  if (!tab || tab.type !== 'terminal') return null
  if (tab.connectionKind === 'serial') {
    return tab.serialPortId && tab.serialPortId > 0 ? -tab.serialPortId : null
  }
  if (tab.connectionKind === 'local') {
    return localHistoryBucket(tab.terminalInstance)
  }
  return tab.sessionId
}

export function subscribeToTerminalData(...args: [
  Terminal,
  TerminalInputRefs,
  TerminalCommandCapture,
  (data: string) => void,
]) {
  const [term, refs, capture, writeTerminalInput] = args
  return term.onData((data) => {
    const terminalID = refs.terminalIDRef.current
    refs.storeRef.current.updateLastUsed(terminalID)
    terminalTrace('input:keypress', { terminalID, len: data.length })
    writeTerminalInput(data)
    const sessionID = resolveSessionId(refs)
    for (const command of capture.feed(data)) {
      if (sessionID !== null) recordCommand(sessionID, command)
    }
  })
}
