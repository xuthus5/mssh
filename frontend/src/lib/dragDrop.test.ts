import { describe, expect, it, vi } from 'vitest'
import { isDragPayload, readDragPayload, setDragPayload } from '@/lib/dragDrop'

describe('dragDrop', () => {
  it('writes and reads a typed payload', () => {
    const store = new Map<string, string>()
    let types: string[] = []
    const event = {
      dataTransfer: {
        get types() { return types },
        setData: vi.fn((type: string, value: string) => {
          store.set(type, value)
          types = [...store.keys()]
        }),
        getData: vi.fn((type: string) => store.get(type) ?? ''),
      },
    }

    setDragPayload(event, 'application/x-test', '42')

    expect(store.get('application/x-test')).toBe('42')
    expect(isDragPayload(event, 'application/x-test')).toBe(true)
    expect(readDragPayload(event, 'application/x-test')).toBe('42')
  })

  it('rejects payloads of another type and empty values', () => {
    const event = {
      dataTransfer: {
        types: ['text/plain'],
        getData: vi.fn((type: string) => type === 'text/plain' ? '42' : ''),
      },
    }

    expect(isDragPayload(event, 'application/x-test')).toBe(false)
    expect(readDragPayload(event, 'application/x-test')).toBe('')
    expect(isDragPayload({ dataTransfer: null }, 'application/x-test')).toBe(false)
    expect(isDragPayload({ dataTransfer: { types: [], getData: () => '42' } }, 'application/x-test')).toBe(true)
  })
})
