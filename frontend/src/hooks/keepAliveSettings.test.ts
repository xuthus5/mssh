import { describe, expect, it } from 'vitest'
import {
  DEFAULT_KEEP_ALIVE_SECONDS,
  MAX_KEEP_ALIVE_SECONDS,
  MIN_KEEP_ALIVE_SECONDS,
  normalizeKeepAliveSeconds,
} from '@/hooks/keepAliveSettings'

describe('normalizeKeepAliveSeconds', () => {
  it('uses the default for missing or non-positive values', () => {
    expect(normalizeKeepAliveSeconds(0)).toBe(DEFAULT_KEEP_ALIVE_SECONDS)
    expect(normalizeKeepAliveSeconds(-1)).toBe(DEFAULT_KEEP_ALIVE_SECONDS)
    expect(normalizeKeepAliveSeconds('invalid')).toBe(DEFAULT_KEEP_ALIVE_SECONDS)
  })

  it('clamps values to the supported range', () => {
    expect(normalizeKeepAliveSeconds(1)).toBe(MIN_KEEP_ALIVE_SECONDS)
    expect(normalizeKeepAliveSeconds(MAX_KEEP_ALIVE_SECONDS + 1)).toBe(MAX_KEEP_ALIVE_SECONDS)
    expect(normalizeKeepAliveSeconds(90)).toBe(90)
  })
})
