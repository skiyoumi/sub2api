export type ChiyiSpeedMode = '' | 'observe' | 'follow'

export function readChiyiSpeedMode(extra: unknown): ChiyiSpeedMode {
  const value = (extra as Record<string, unknown> | null)?.chiyi_speed_mode
  return value === 'observe' || value === 'follow' ? value : ''
}

export function withChiyiSpeedMode(
  extra: Record<string, unknown> | undefined,
  platform: string,
  type: string,
  mode: ChiyiSpeedMode,
): Record<string, unknown> | undefined {
  if (!mode && !extra?.chiyi_speed_mode) return extra
  const next = { ...(extra || {}) }
  if (platform === 'openai' && type === 'apikey' && mode) next.chiyi_speed_mode = mode
  else delete next.chiyi_speed_mode
  return next
}
