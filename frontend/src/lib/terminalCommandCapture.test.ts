import type { Terminal } from '@xterm/xterm'
import { describe, expect, it, vi } from 'vitest'
import { createTerminalCommandLineSource, TerminalCommandCapture } from '@/lib/terminalCommandCapture'

function fakeTerminal(options: { lines: string[]; baseY: number; cursorY: number; cursorX: number }): Terminal {
  const { lines, baseY, cursorY, cursorX } = options
  return {
    buffer: {
      active: {
        baseY,
        cursorY,
        cursorX,
        getLine: (index: number) => {
          const text = lines[index - baseY]
          return text === undefined ? undefined : { translateToString: () => text }
        },
      },
    },
  } as unknown as Terminal
}

describe('TerminalCommandCapture', () => {
  it('captures submitted commands and editing controls', () => {
    const capture = new TerminalCommandCapture()
    expect(capture.feed('git stats\u007fus\r')).toEqual(['git status'])
    expect(capture.feed('echo secret\u0015pwd\r')).toEqual(['pwd'])
    expect(capture.feed('git checkout wrong\u0017main\r')).toEqual(['git checkout main'])
  })

  it('ignores ANSI navigation and tmux prefix sequences', () => {
    const capture = new TerminalCommandCapture()
    expect(capture.feed('ls\u001b[A\u0002c\r')).toEqual(['ls'])
  })

  it('captures multiline pasted commands independently', () => {
    const capture = new TerminalCommandCapture()
    expect(capture.feed('echo one\necho two\r')).toEqual(['echo one', 'echo two'])
  })

  it('exposes the in-progress buffer via current()', () => {
    const capture = new TerminalCommandCapture()
    capture.feed('git st')
    expect(capture.current()).toBe('git st')
    capture.feed('\u007f')
    expect(capture.current()).toBe('git s')
  })

  it('records the shell-completed command from the visible terminal line', () => {
    let visible = ''
    const begin = vi.fn(() => ({ line: 10, column: 8 }))
    const read = vi.fn(() => visible)
    const capture = new TerminalCommandCapture({ begin, read })

    capture.feed('ls /us')
    visible = 'ls /usr/'
    capture.feed('\t')
    visible = 'ls /usr/local'
    capture.feed('local')

    expect(capture.feed('\r')).toEqual(['ls /usr/local'])
    expect(begin).toHaveBeenCalledOnce()
    expect(read).toHaveBeenCalledWith({ line: 10, column: 8 })
  })

  it('falls back to the key buffer when the visible line is unavailable', () => {
    const capture = new TerminalCommandCapture({ begin: () => ({ line: 0, column: 2 }), read: () => '' })

    expect(capture.feed('pwd\r')).toEqual(['pwd'])
  })

  it('restarts line tracking after Ctrl+C', () => {
    const begin = vi.fn(() => ({ line: 0, column: 2 }))
    const capture = new TerminalCommandCapture({ begin, read: () => 'pwd' })

    capture.feed('discard\u0003pwd\r')

    expect(begin).toHaveBeenCalledTimes(2)
    expect(capture.current()).toBe('')
  })
})

describe('createTerminalCommandLineSource', () => {
  it('starts at the active cursor position', () => {
    const term = fakeTerminal({ lines: ['/home/user$ ls /usr/local'], baseY: 10, cursorY: 0, cursorX: 12 })
    const source = createTerminalCommandLineSource(term)

    expect(source.begin()).toEqual({ line: 10, column: 12 })
  })

  it('reads from the input start column to the cursor position', () => {
    const source = createTerminalCommandLineSource(fakeTerminal({
      lines: ['/home/user$ ls /usr/local'], baseY: 10, cursorY: 0, cursorX: 25,
    }))

    expect(source.read({ line: 10, column: 12 })).toBe('ls /usr/local')
  })

  it('joins wrapped command lines without inserting newlines', () => {
    const source = createTerminalCommandLineSource(fakeTerminal({
      lines: ['/home/user$ echo aaaa', 'bbbb'], baseY: 10, cursorY: 1, cursorX: 4,
    }))

    expect(source.read({ line: 10, column: 12 })).toBe('echo aaaabbbb')
  })

  it('stops at the cursor before a right-side prompt', () => {
    const source = createTerminalCommandLineSource(fakeTerminal({
      lines: ['/home/user$ ls -la          git:main'], baseY: 10, cursorY: 0, cursorX: 20,
    }))

    expect(source.read({ line: 10, column: 12 })).toBe('ls -la')
  })

  it('returns empty text for stale positions and truncated lines', () => {
    const source = createTerminalCommandLineSource(fakeTerminal({
      lines: ['/home/user$ pwd'], baseY: 10, cursorY: 0, cursorX: 12,
    }))

    expect(source.read({ line: 11, column: 0 })).toBe('')
    expect(source.read({ line: 10, column: 99 })).toBe('')
  })
})
