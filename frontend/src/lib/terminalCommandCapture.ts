import type { Terminal } from '@xterm/xterm'

export interface CommandLinePosition {
  line: number
  column: number
}

export interface TerminalCommandLineSource {
  begin: () => CommandLinePosition | null
  read: (position: CommandLinePosition) => string
}

/** Read the command currently rendered on the active terminal line(s). */
export function createTerminalCommandLineSource(term: Terminal): TerminalCommandLineSource {
  return {
    begin: () => {
      const active = term.buffer?.active
      if (!active) return null
      return { line: active.baseY + active.cursorY, column: active.cursorX }
    },
    read: (position) => {
      const active = term.buffer?.active
      if (!active) return ''
      const endLine = active.baseY + active.cursorY
      if (endLine < position.line) return ''
      const endColumn = active.cursorX
      const parts: string[] = []
      for (let index = position.line; index <= endLine; index += 1) {
        const text = active.getLine(index)?.translateToString(false) ?? ''
        const start = index === position.line ? Math.min(position.column, text.length) : 0
        const end = index === endLine ? Math.max(start, Math.min(endColumn, text.length)) : text.length
        parts.push(text.slice(start, end))
      }
      return parts.join('').trim()
    },
  }
}

export class TerminalCommandCapture {
  private buffer = ''
  private escape = false
  private tmuxPrefix = false
  private lineStart: CommandLinePosition | null = null

  constructor(private readonly lineSource?: TerminalCommandLineSource) {}

  current(): string {
    return this.buffer
  }

  feed(data: string): string[] {
    const commands: string[] = []
    for (const character of data) {
      if (this.lineSource && this.lineStart === null && character !== '\r' && character !== '\n') {
        this.lineStart = this.lineSource.begin()
      }
      if (this.escape) {
        if (character === '[' || character === ']' || character === 'O') continue
        if (character >= '@' && character <= '~') this.escape = false
        continue
      }
      if (this.tmuxPrefix) { this.tmuxPrefix = false; continue }
      if (character === '\u001b') { this.escape = true; continue }
      if (character === '\u0002') { this.tmuxPrefix = true; continue }
      if (character === '\r' || character === '\n') {
        const visible = this.lineStart ? this.lineSource?.read(this.lineStart) ?? '' : ''
        const command = (visible || this.buffer).trim()
        if (command) commands.push(command)
        this.buffer = ''
        this.lineStart = null
        continue
      }
      if (character === '\u007f' || character === '\b') { this.buffer = this.buffer.slice(0, -1); continue }
      if (character === '\u0015' || character === '\u0003') {
        this.buffer = ''
        if (character === '\u0003') this.lineStart = null
        continue
      }
      if (character === '\u0017') { this.buffer = this.buffer.trimEnd().replace(/\S+$/, ''); continue }
      if (character >= ' ') this.buffer += character
    }
    return commands
  }
}
