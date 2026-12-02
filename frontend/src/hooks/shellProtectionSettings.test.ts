import { describe, expect, it } from 'vitest'
import { DEFAULT_SHELL_PROTECTION, normalizeShellProtection } from '@/hooks/shellProtectionSettings'

describe('normalizeShellProtection', () => {
  it('keeps explicit boolean values', () => {
    expect(normalizeShellProtection(true)).toBe(true)
    expect(normalizeShellProtection(false)).toBe(false)
  })

  it('falls back to enabled for invalid values', () => {
    expect(normalizeShellProtection(undefined)).toBe(DEFAULT_SHELL_PROTECTION)
    expect(normalizeShellProtection('false')).toBe(DEFAULT_SHELL_PROTECTION)
  })
})
