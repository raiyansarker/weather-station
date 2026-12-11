/**
 * Client for the public, unauthenticated API: `/api/v1/public/*`.
 *
 * Values are aggregated across the whole station network, never per device, and
 * every metric is independent: a dead barometer costs you pressure and nothing
 * else, so each metric arrives as its own series that may simply be empty.
 *
 * The payload shapes here mirror `api/models/public.go` exactly.
 */

export type Metric = 'temperature' | 'humidity' | 'pressure'
export type RangeKey = 'day' | 'week' | 'month'
export type Resolution = 'hourly' | 'daily'

const BASE = (
  import.meta.env.VITE_PUBLIC_API_BASE ?? 'https://api.weather.raiyansarker.com'
).replace(/\/+$/, '')

/* ------------------------------------------------------------ wire shapes */

export type ApiStat = { mean: number; min: number; max: number }
/**
 * `stations` arrives with the per-metric contract. It is optional here because a
 * deployment may still serve the previous shape, where coverage counts sat on the
 * bucket instead of inside each metric.
 */
export type ApiMetricStat = ApiStat & { stations?: number }
export type ApiBucketStat = ApiMetricStat & { samples?: number; rejected?: number }

export type ApiNetwork = {
  name: string
  stations: number
  stations_reporting: number
  sensors: string[]
  cadence_minutes: number
  timezone: string
}

export type ApiCurrent = {
  network: ApiNetwork
  current: {
    recorded_at: string | null
    temperature_c: ApiMetricStat | null
    relative_humidity_pct: ApiMetricStat | null
    pressure_hpa: ApiMetricStat | null
  }
  observing_since: string | null
  stale: boolean
  generated_at: string
}

export type ApiBucket = {
  start: string
  temperature: ApiBucketStat | null
  humidity: ApiBucketStat | null
  pressure: ApiBucketStat | null
  /** Previous contract only: counts for the whole bucket. */
  stations?: number
  samples?: number
  rejected?: number
}

export type ApiReadings = {
  range: RangeKey
  resolution: Resolution
  timezone: string
  from: string
  to: string
  generated_at: string
  buckets: ApiBucket[]
}

/* --------------------------------------------------------- app-side shapes */

/** One bucket of one metric. `min`/`max` are the spread inside that bucket. */
export type Point = {
  t: number
  mean: number
  min: number
  max: number
  stations: number
  samples: number
}

export type Snapshot = {
  network: ApiNetwork
  /** Newest contributing reading across all metrics, or null when nothing is live. */
  recordedAt: number | null
  observingSince: number | null
  stale: boolean
  generatedAt: number
  metrics: Record<Metric, ApiMetricStat | null>
}

export type RangeData = {
  range: RangeKey
  resolution: Resolution
  timezone: string
  from: number
  to: number
  generatedAt: number
  /** A metric with no valid reading in the window is simply an empty array. */
  points: Record<Metric, Point[]>
}

/* ------------------------------------------------------------------ errors */

export class ApiError extends Error {
  status: number

  constructor(message: string, status: number) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

async function request<T>(path: string, signal?: AbortSignal): Promise<T> {
  let response: Response
  try {
    response = await fetch(`${BASE}${path}`, {
      signal,
      headers: { Accept: 'application/json' },
    })
  } catch (cause) {
    if (cause instanceof DOMException && cause.name === 'AbortError') throw cause
    throw new ApiError('The network could not be reached.', 0)
  }

  if (!response.ok) {
    const detail = await response
      .json()
      .then((body: { error?: string }) => body?.error)
      .catch(() => undefined)
    throw new ApiError(detail ?? `Request failed with ${response.status}.`, response.status)
  }

  return (await response.json()) as T
}

/* ---------------------------------------------------------------- mapping */

const METRIC_KEYS: Record<Metric, 'temperature' | 'humidity' | 'pressure'> = {
  temperature: 'temperature',
  humidity: 'humidity',
  pressure: 'pressure',
}

const CURRENT_KEYS: Record<Metric, 'temperature_c' | 'relative_humidity_pct' | 'pressure_hpa'> = {
  temperature: 'temperature_c',
  humidity: 'relative_humidity_pct',
  pressure: 'pressure_hpa',
}

const timestamp = (iso: string | null) => (iso ? Date.parse(iso) : null)

function toSnapshot(body: ApiCurrent): Snapshot {
  const metrics = {} as Snapshot['metrics']
  for (const metric of ['temperature', 'humidity', 'pressure'] as Metric[]) {
    const stat = body.current[CURRENT_KEYS[metric]]
    metrics[metric] = stat ? { ...stat } : null
  }
  return {
    network: body.network,
    recordedAt: timestamp(body.current.recorded_at),
    observingSince: timestamp(body.observing_since),
    stale: body.stale,
    generatedAt: Date.parse(body.generated_at),
    metrics,
  }
}

function toRangeData(body: ApiReadings): RangeData {
  const points = {} as Record<Metric, Point[]>
  for (const metric of ['temperature', 'humidity', 'pressure'] as Metric[]) {
    const key = METRIC_KEYS[metric]
    points[metric] = []
    for (const bucket of body.buckets) {
      const stat = bucket[key]
      if (!stat) continue
      points[metric].push({
        t: Date.parse(bucket.start),
        mean: stat.mean,
        min: stat.min,
        max: stat.max,
        stations: stat.stations ?? bucket.stations ?? 0,
        samples: stat.samples ?? bucket.samples ?? 0,
      })
    }
  }
  return {
    range: body.range,
    resolution: body.resolution,
    timezone: body.timezone,
    from: Date.parse(body.from),
    to: Date.parse(body.to),
    generatedAt: Date.parse(body.generated_at),
    points,
  }
}

/* ------------------------------------------------------------------ calls */

export async function getSnapshot(signal?: AbortSignal): Promise<Snapshot> {
  return toSnapshot(await request<ApiCurrent>('/api/v1/public/current', signal))
}

export async function getRange(range: RangeKey, signal?: AbortSignal): Promise<RangeData> {
  return toRangeData(await request<ApiReadings>(`/api/v1/public/readings?range=${range}`, signal))
}

export const apiBase = BASE
