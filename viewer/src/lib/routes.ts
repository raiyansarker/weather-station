import type { Metric, RangeKey } from '../data/station'
import { METRICS } from '../data/station'

export type Screen = 'now' | 'history' | Metric

export const METRIC_KEYS = Object.keys(METRICS) as Metric[]

/** Left-to-right order of the tab bar; drives the direction of the page slide. */
export const SCREEN_ORDER: Record<Screen, number> = {
  now: 0,
  temperature: 1,
  humidity: 2,
  pressure: 3,
  history: 4,
}

export function basePath(pathname: string): string {
  const [first] = pathname.split('/').filter(Boolean)
  return first ? `/${first}` : '/'
}

export function screenOf(pathname: string): Screen {
  const base = basePath(pathname).slice(1)
  if (!base) return 'now'
  if (base === 'history') return 'history'
  return (METRIC_KEYS as string[]).includes(base) ? (base as Metric) : 'now'
}

export function rangeOf(pathname: string, fallback: RangeKey = 'week'): RangeKey {
  const parts = pathname.split('/').filter(Boolean)
  const last = parts[parts.length - 1]
  return last === 'day' || last === 'week' || last === 'month' ? last : fallback
}

/** +1 when the new screen sits further right in the tab bar, -1 when further left. */
export function directionBetween(from: Screen, to: Screen): 1 | -1 {
  return SCREEN_ORDER[to] >= SCREEN_ORDER[from] ? 1 : -1
}

export const href = {
  now: '/',
  history: (range: RangeKey) => `/history/${range}`,
  metric: (metric: Metric, range: RangeKey) => `/${metric}/${range}`,
}
