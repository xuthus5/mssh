export const SHELL_PROTECTION_SETTING_KEY = 'terminal.shell_protection'
export const DEFAULT_SHELL_PROTECTION = true

export function normalizeShellProtection(value: unknown): boolean {
  return typeof value === 'boolean' ? value : DEFAULT_SHELL_PROTECTION
}
