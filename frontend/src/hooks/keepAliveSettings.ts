export const DEFAULT_KEEP_ALIVE_SECONDS = 60
export const MIN_KEEP_ALIVE_SECONDS = 5
export const MAX_KEEP_ALIVE_SECONDS = 86400

export function normalizeKeepAliveSeconds(value: unknown): number {
  const parsed = typeof value === 'number' ? value : Number(value)
  if (!Number.isFinite(parsed) || parsed <= 0) return DEFAULT_KEEP_ALIVE_SECONDS
  if (parsed < MIN_KEEP_ALIVE_SECONDS) return MIN_KEEP_ALIVE_SECONDS
  if (parsed > MAX_KEEP_ALIVE_SECONDS) return MAX_KEEP_ALIVE_SECONDS
  return Math.floor(parsed)
}
