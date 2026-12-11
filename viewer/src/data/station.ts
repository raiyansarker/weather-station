/**
 * What a metric is: its unit, its bands, and how to draw it.
 *
 * The readings themselves do not live here. They come from the public API
 * (`data/network.tsx`), already reduced to one point per bucket per metric, so a
 * metric that no station can currently measure is simply an empty series rather
 * than a gap the UI has to guess about.
 */

export type { Metric, Point, RangeKey } from './api'
import type { Metric, Point, RangeKey } from './api'

/** A comfort/behaviour band. `max` is the inclusive upper edge, ascending. */
export type Band = {
  max: number
  name: string
  /** Chart and bar colour. */
  tone: string
  /** The same hue, dark enough to read as text on white. */
  ink: string
  note: string
}

export type Glyph = 'thermometer' | 'droplet' | 'gauge'

export type MetricSpec = {
  key: Metric
  label: string
  /** Compact label for chips and rows. */
  short: string
  unit: string
  digits: number
  accent: string
  glyph: Glyph
  bands: Band[]
}

export const METRICS: Record<Metric, MetricSpec> = {
  temperature: {
    key: "temperature",
    label: "Temperature",
    short: "Temp",
    unit: "°C",
    digits: 1,
    accent: "#d8813a",
    glyph: "thermometer",
    bands: [
      {
        max: 18,
        name: "Cool",
        tone: "#4e9dc6",
        ink: "#2b6d90",
        note: "The sensor is reading below 18 °C.",
      },
      {
        max: 26,
        name: "Mild",
        tone: "#5da884",
        ink: "#35735a",
        note: "Mild air — the range a room is usually held at.",
      },
      {
        max: 32,
        name: "Warm",
        tone: "#dfa03c",
        ink: "#8a5613",
        note: "Warm air. Evaporation slows and the air holds its heat into the evening.",
      },
      {
        max: Infinity,
        name: "Hot",
        tone: "#ce5d44",
        ink: "#9e3925",
        note: "Hot air at the sensor, above 32 °C.",
      },
    ],
  },
  humidity: {
    key: "humidity",
    label: "Humidity",
    short: "Humidity",
    unit: "%",
    digits: 0,
    accent: "#2f80bf",
    glyph: "droplet",
    bands: [
      {
        max: 40,
        name: "Dry",
        tone: "#b99a63",
        ink: "#7a6230",
        note: "Air this dry pulls moisture out of paper, wood and skin.",
      },
      {
        max: 60,
        name: "Comfortable",
        tone: "#5da884",
        ink: "#35735a",
        note: "The band most occupied rooms are held at.",
      },
      {
        max: 75,
        name: "Humid",
        tone: "#3f87c0",
        ink: "#2a6a9e",
        note: "Heavy air — sweat evaporates slowly and rooms feel warmer than they are.",
      },
      {
        max: Infinity,
        name: "Very humid",
        tone: "#6a62b4",
        ink: "#4b4790",
        note: "Close to saturation. Condensation forms on anything cooler than the air.",
      },
    ],
  },
  pressure: {
    key: "pressure",
    label: "Pressure",
    short: "Pressure",
    unit: "hPa",
    digits: 0,
    accent: "#5b5fbe",
    glyph: "gauge",
    bands: [
      {
        max: 1000,
        name: "Low",
        tone: "#b9567c",
        ink: "#8d3559",
        note: "Below 1000 hPa. Low pressure is what unsettled weather sits in.",
      },
      {
        max: 1013,
        name: "Below normal",
        tone: "#d09a5a",
        ink: "#8a5c22",
        note: "Under the 1013 hPa standard atmosphere.",
      },
      {
        max: 1020,
        name: "Normal",
        tone: "#5da884",
        ink: "#35735a",
        note: "Around the standard atmosphere of 1013 hPa.",
      },
      {
        max: Infinity,
        name: "High",
        tone: "#3f87c0",
        ink: "#2a6a9e",
        note: "Settled, sinking air — usually fair and dry.",
      },
    ],
  },
};

export const METRIC_LIST: MetricSpec[] = [
  METRICS.temperature,
  METRICS.humidity,
  METRICS.pressure,
];

/* ------------------------------------------------------------------- ranges */

export type RangeSpec = {
  key: RangeKey
  label: string
  /** Compact label for the segmented control. */
  short: string
}

export const RANGES: RangeSpec[] = [
  { key: 'day', label: '24 hours', short: '24 h' },
  { key: 'week', label: '7 days', short: '7 d' },
  { key: 'month', label: '30 days', short: '30 d' },
]

export function rangeSpec(key: RangeKey): RangeSpec {
  return RANGES.find((r) => r.key === key) ?? RANGES[1]
}

/* --------------------------------------------------------------- statistics */

export type Stats = {
  min: number
  max: number
  mean: number
  first: number
  last: number
  change: number
}

/** Extremes across the whole span, the mean of the bucket means, and drift. */
export function statsOf(points: Point[]): Stats | null {
  if (points.length === 0) return null
  let min = Infinity
  let max = -Infinity
  let total = 0
  for (const p of points) {
    if (p.min < min) min = p.min
    if (p.max > max) max = p.max
    total += p.mean
  }
  const first = points[0].mean
  const last = points[points.length - 1].mean
  return { min, max, mean: total / points.length, first, last, change: last - first }
}

/** How much movement counts as a real trend, per metric. */
const TREND_STEP: Record<Metric, number> = {
  temperature: 0.6,
  humidity: 3,
  pressure: 0.7,
}

export type Trend = { delta: number; word: 'rising' | 'falling' | 'steady' }

export function trendOf(points: Point[], metric: Metric): Trend {
  const delta =
    points.length > 1 ? points[points.length - 1].mean - points[0].mean : 0
  const step = TREND_STEP[metric]
  if (Math.abs(delta) < step) return { delta, word: 'steady' }
  return { delta, word: delta > 0 ? 'rising' : 'falling' }
}

/* -------------------------------------------------------------------- bands */

export function bandFor(spec: MetricSpec, value: number): Band {
  return spec.bands.find((b) => value <= b.max) ?? spec.bands[spec.bands.length - 1]
}

export type Dwell = { band: Band; share: number }

/** Share of a range spent inside each band, biggest first. */
export function dwellOf(spec: MetricSpec, points: Point[]): Dwell[] {
  if (points.length === 0) return []
  const counts = new Map<string, number>()
  for (const p of points) {
    const name = bandFor(spec, p.mean).name
    counts.set(name, (counts.get(name) ?? 0) + 1)
  }
  return spec.bands
    .map((band) => ({ band, share: (counts.get(band.name) ?? 0) / points.length }))
    .filter((d) => d.share > 0)
    .sort((a, b) => b.share - a.share)
}

/* ------------------------------------------------------------------ formats */

const clockFmt = new Intl.DateTimeFormat("en-US", {
  hour: "numeric",
  minute: "2-digit",
});
const hourFmt = new Intl.DateTimeFormat("en-US", { hour: "numeric" });
const weekdayShortFmt = new Intl.DateTimeFormat("en-US", { weekday: "short" });
const weekdayLongFmt = new Intl.DateTimeFormat("en-US", { weekday: "long" });
const dateFmt = new Intl.DateTimeFormat("en-US", {
  month: "short",
  day: "numeric",
});
const todayFmt = new Intl.DateTimeFormat("en-US", {
  month: "short",
  day: "numeric",
});

export const clock = (t: number) => clockFmt.format(t);
export const hourLabel = (t: number) => hourFmt.format(t);
export const dayShort = (t: number) => weekdayShortFmt.format(t);
export const dayLong = (t: number) => weekdayLongFmt.format(t);
export const dateShort = (t: number) => dateFmt.format(t);

/** "Today" for today's date, otherwise the weekday name. */
export function dayHeading(t: number): string {
  const isToday = new Date(t).toDateString() === new Date().toDateString();
  return isToday ? "Today" : dayLong(t);
}

/** Axis label for a point, chosen for the span the chart covers. */
export function axisLabel(t: number, range: RangeKey): string {
  if (range === "day") return hourLabel(t);
  if (range === "week") return dayShort(t);
  return todayFmt.format(t);
}

export function formatValue(spec: MetricSpec, value: number): string {
  return value.toFixed(spec.digits);
}

export function formatDelta(spec: MetricSpec, delta: number): string {
  const sign = delta > 0 ? "+" : delta < 0 ? "−" : "±";
  const digits = spec.unit === "%" ? 0 : 1;
  const suffix = spec.unit === "%" ? " pts" : ` ${spec.unit}`;
  return `${sign}${Math.abs(delta).toFixed(digits)}${suffix}`;
}

/** "2 stations", or empty when the deployment does not expose the count. */
export function stationNote(count?: number): string {
  if (!count) return ''
  return `${count} station${count === 1 ? '' : 's'}`
}

export function withUnit(spec: MetricSpec, value: number): string {
  return `${formatValue(spec, value)}${spec.unit === "%" ? "%" : ` ${spec.unit}`}`;
}
