import { motion } from 'framer-motion'
import { useNavigate, useParams } from 'react-router-dom'

import { Eyebrow, surface } from '../components/Card'
import { Segmented } from '../components/Segmented'
import { Droplet, Gauge, GlyphIcon, Thermometer } from '../components/icons'
import { useNetwork } from '../data/network'
import {
  METRICS,
  RANGES,
  bandFor,
  clock,
  dateShort,
  dayHeading,
  formatValue,
  statsOf,
  type Metric,
  type Point,
  type RangeKey,
} from '../data/station'
import { rise, stagger } from '../lib/motion'
import { href } from '../lib/routes'

type Props = {
  onMenu: () => void
}

const summaryMetrics: Metric[] = ['temperature', 'humidity', 'pressure']
const DASH = '—'

/** One bucket as it appears in a table: any metric may be missing. */
type Row = {
  t: number
  samples: number
  temperature?: Point
  humidity?: Point
  pressure?: Point
}

/** Merge the three per-metric series into one row per bucket, newest first. */
function mergeRows(byMetric: { temperature: Point[]; humidity: Point[]; pressure: Point[] }): Row[] {
  const rows = new Map<number, Row>()
  for (const metric of summaryMetrics) {
    for (const point of byMetric[metric]) {
      const row = rows.get(point.t) ?? { t: point.t, samples: 0 }
      row[metric] = point
      row.samples = Math.max(row.samples, point.samples)
      rows.set(point.t, row)
    }
  }
  return [...rows.values()].sort((a, b) => b.t - a.t)
}

const pressureText = (spec = METRICS.pressure, point?: Point) =>
  point ? `${formatValue(spec, point.mean)} hPa` : DASH

export function HistoryScreen({ onMenu }: Props) {
  const params = useParams<{ range?: string }>()
  const range: RangeKey = params.range === 'day' || params.range === 'month' ? params.range : 'week'
  const navigate = useNavigate()
  const { ranges } = useNetwork()

  const data = ranges[range]
  const tempSpec = METRICS.temperature
  const pressureSpec = METRICS.pressure

  if (!data) {
    return (
      <div className="px-4 pt-[max(1.75rem,env(safe-area-inset-top))] pb-6 lg:px-8 lg:pt-9">
        <p className="text-sm text-soft">Loading history…</p>
      </div>
    )
  }

  const rows = mergeRows(data.points)
  const tempStats = statsOf(data.points.temperature)
  const span = tempStats ? tempStats.max - tempStats.min || 1 : 1
  const hourly = data.resolution === 'hourly'

  return (
    <motion.div
      variants={stagger}
      initial="hidden"
      animate="show"
      className="px-4 pt-[max(1.75rem,env(safe-area-inset-top))] pb-6 lg:px-8 lg:pt-9"
    >
      <motion.div
        variants={rise}
        className="flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between lg:gap-6"
      >
        <div>
          <h1 className="font-display text-[1.9rem] leading-none font-semibold tracking-[-0.03em] lg:text-[2.3rem]">
            History
          </h1>
          <p className="mt-1.5 font-mono text-[9px] tracking-[0.12em] text-soft uppercase">
            {rows.length > 0
              ? `${rows.length} ${hourly ? 'hours' : 'days'} · network average · newest first`
              : 'nothing reported in this range'}
          </p>
        </div>

        <div className="flex items-center gap-2 lg:gap-3">
          <div className="flex-1 lg:w-[19rem] lg:flex-none">
            <Segmented
              label="Range"
              size="sm"
              value={range}
              onChange={(next) => navigate(href.history(next))}
              options={RANGES.map((r) => ({ key: r.key, label: r.label }))}
            />
          </div>
          <button
            type="button"
            onClick={onMenu}
            aria-label="Network details"
            className="grid size-9 shrink-0 place-items-center rounded-full border border-white/80 bg-white/80 text-ink/70 shadow-[0_6px_16px_-12px_rgba(14,36,48,0.5)] backdrop-blur transition-colors hover:bg-white hover:text-ink"
          >
            <span className="text-lg leading-none tracking-[0.1em]">···</span>
          </button>
        </div>
      </motion.div>

      <motion.div variants={rise} className="mt-4 grid grid-cols-3 gap-2.5 lg:mt-6 lg:gap-4">
        {summaryMetrics.map((key) => {
          const spec = METRICS[key]
          const stats = statsOf(data.points[key])
          return (
            <button
              key={key}
              type="button"
              onClick={() => navigate(href.metric(key, range))}
              aria-label={`${spec.label} detail`}
              className={`${surface} group px-3 py-2.5 text-left transition-colors hover:bg-white lg:px-5 lg:py-4`}
            >
              <span className="flex items-center gap-1.5 text-soft">
                <GlyphIcon
                  glyph={spec.glyph}
                  className="size-3 lg:size-3.5"
                  style={{ color: spec.accent }}
                />
                <span className="font-mono text-[8.5px] tracking-[0.12em] uppercase lg:text-[10px]">
                  {spec.short}
                </span>
              </span>
              {stats ? (
                <>
                  <span className="nums font-display mt-1.5 block text-[1.15rem] leading-none font-medium tracking-[-0.02em] lg:mt-2 lg:text-[1.9rem]">
                    {formatValue(spec, stats.mean)}
                    <span className="ml-0.5 font-sans text-[0.62rem] font-normal text-soft lg:text-[0.8rem]">
                      {spec.unit}
                    </span>
                  </span>
                  <span
                    className="mt-1 block truncate text-[0.66rem] leading-tight lg:mt-1.5 lg:text-[0.78rem]"
                    style={{ color: bandFor(spec, stats.last).ink }}
                  >
                    {bandFor(spec, stats.last).name.toLowerCase()}
                  </span>
                  <span className="mt-1 hidden font-mono text-[9.5px] text-soft lg:block">
                    {formatValue(spec, stats.min)} – {formatValue(spec, stats.max)} {spec.unit}
                  </span>
                </>
              ) : (
                <span className="mt-1.5 block font-mono text-[10px] text-soft lg:mt-2">
                  not reporting
                </span>
              )}
            </button>
          )
        })}
      </motion.div>

      <motion.div variants={rise} className={`${surface} mt-4 overflow-hidden lg:mt-6`}>
        {rows.length === 0 ? (
          <p className="px-4 py-6 text-sm text-soft">
            No station has reported anything in this range.
          </p>
        ) : hourly ? (
          <>
            <div className="hidden items-center gap-4 border-b border-ink/8 px-6 py-3 lg:grid lg:grid-cols-[8rem_minmax(0,1fr)_6rem_6rem]">
              <Eyebrow className="text-soft">Hour</Eyebrow>
              <span className="font-mono text-[9px] tracking-[0.16em] text-soft uppercase">
                Temperature
              </span>
              <Eyebrow className="text-right text-soft">Humidity</Eyebrow>
              <Eyebrow className="text-right text-soft">Pressure</Eyebrow>
            </div>

            <ul className="divide-y divide-ink/6">
              {rows.map((row, index) => {
                const isLatest = index === 0
                const tempBand = row.temperature
                  ? bandFor(tempSpec, row.temperature.mean)
                  : undefined
                const label = isLatest ? 'Now' : clock(row.t)
                return (
                  <li key={row.t}>
                    {/* phone: two lines per hour */}
                    <div className="flex items-center justify-between gap-3 px-4 py-1.5 lg:hidden">
                      <span
                        className={`w-14 font-mono text-[10px] ${isLatest ? 'font-medium text-ink' : 'text-soft'}`}
                      >
                        {label}
                      </span>
                      <span className="nums font-display w-12 text-right text-[0.95rem] font-medium">
                        {row.temperature ? `${formatValue(tempSpec, row.temperature.mean)}°` : DASH}
                      </span>
                      <span className="nums font-mono w-9 text-right text-[10px] text-humid-ink">
                        {row.humidity ? `${Math.round(row.humidity.mean)}%` : DASH}
                      </span>
                      <span className="nums font-mono w-11 text-right text-[10px] text-press-ink">
                        {row.pressure ? formatValue(pressureSpec, row.pressure.mean) : DASH}
                      </span>
                    </div>

                    {/* desk: one wide row with the hour's span drawn in the middle */}
                    <div className="hidden grid-cols-[8rem_minmax(0,1fr)_6rem_6rem] items-center gap-4 px-6 py-2 lg:grid">
                      <span
                        className={`font-mono text-[11px] ${isLatest ? 'font-medium text-ink' : 'text-soft'}`}
                      >
                        {label}
                      </span>
                      <span className="flex items-center gap-3">
                        {row.temperature && tempStats ? (
                          <>
                            <span className="relative h-[6px] w-full max-w-[24rem] rounded-full bg-ink/8">
                              <span
                                className="absolute inset-y-0 w-[6px] rounded-full"
                                style={{
                                  left: `${((row.temperature.mean - tempStats.min) / span) * 100}%`,
                                  backgroundColor: tempBand?.tone,
                                }}
                              />
                            </span>
                            <span className="nums font-mono text-[10.5px] text-soft">
                              {formatValue(tempSpec, row.temperature.mean)}°
                            </span>
                          </>
                        ) : (
                          <span className="font-mono text-[10.5px] text-soft">{DASH}</span>
                        )}
                      </span>
                      <span className="nums text-right font-mono text-[11px] text-humid-ink">
                        {row.humidity ? `${Math.round(row.humidity.mean)}%` : DASH}
                      </span>
                      <span className="nums text-right font-mono text-[11px] text-press-ink">
                        {pressureText(pressureSpec, row.pressure)}
                      </span>
                    </div>
                  </li>
                )
              })}
            </ul>
          </>
        ) : (
          <>
            <div className="hidden grid-cols-[10rem_minmax(0,1fr)_4rem_4rem_5.5rem_5.5rem] items-center gap-4 border-b border-ink/8 px-6 py-3 lg:grid">
              <Eyebrow className="text-soft">Day</Eyebrow>
              <span className="font-mono text-[9px] tracking-[0.16em] text-soft uppercase">
                Temperature span
              </span>
              <Eyebrow className="text-right text-soft">High</Eyebrow>
              <Eyebrow className="text-right text-soft">Low</Eyebrow>
              <Eyebrow className="text-right text-soft">Humidity</Eyebrow>
              <Eyebrow className="text-right text-soft">Pressure</Eyebrow>
            </div>

            <ul className="divide-y divide-ink/6">
              {rows.map((row) => {
                const temp = row.temperature
                const dayBand = temp ? bandFor(tempSpec, temp.mean) : undefined
                const left = temp && tempStats ? ((temp.min - tempStats.min) / span) * 100 : 0
                const width = temp && tempStats ? ((temp.max - temp.min) / span) * 100 : 0
                return (
                  <li
                    key={row.t}
                    className="px-4 py-3 lg:grid lg:grid-cols-[10rem_minmax(0,1fr)_4rem_4rem_5.5rem_5.5rem] lg:items-center lg:gap-4 lg:px-6 lg:py-3.5"
                  >
                    <div className="flex items-start justify-between gap-3 lg:block">
                      <div>
                        <p className="font-display text-[0.98rem] leading-tight font-semibold tracking-[-0.01em] lg:text-[1.05rem]">
                          {dayHeading(row.t)}
                        </p>
                        <p className="font-mono text-[9px] tracking-[0.1em] text-soft uppercase">
                          {dateShort(row.t)} · {row.samples}{' '}
                          {row.samples === 1 ? 'reading' : 'readings'}
                        </p>
                      </div>
                      <div className="flex items-baseline gap-2 lg:hidden">
                        <span className="nums font-display text-[1.15rem] leading-none font-medium">
                          {temp ? `${Math.round(temp.max)}°` : DASH}
                        </span>
                        <span className="nums font-display text-[1.15rem] leading-none font-medium text-soft">
                          {temp ? `${Math.round(temp.min)}°` : DASH}
                        </span>
                      </div>
                    </div>

                    <div className="mt-2 h-[4px] w-full rounded-full bg-ink/8 lg:mt-0">
                      {temp ? (
                        <div
                          className="h-[4px] rounded-full"
                          style={{
                            marginLeft: `${left}%`,
                            width: `${Math.max(width, 3)}%`,
                            backgroundColor: dayBand?.tone,
                          }}
                        />
                      ) : null}
                    </div>

                    <span className="nums hidden text-right font-display text-[1.05rem] font-medium lg:block">
                      {temp ? `${Math.round(temp.max)}°` : DASH}
                    </span>
                    <span className="nums hidden text-right font-display text-[1.05rem] font-medium text-soft lg:block">
                      {temp ? `${Math.round(temp.min)}°` : DASH}
                    </span>
                    <span className="nums hidden text-right font-mono text-[10.5px] text-humid-ink lg:block">
                      {row.humidity ? `${Math.round(row.humidity.mean)}%` : DASH}
                    </span>
                    <span className="nums hidden text-right font-mono text-[10.5px] text-press-ink lg:block">
                      {pressureText(pressureSpec, row.pressure)}
                    </span>

                    <div className="mt-2 flex items-center gap-3 font-mono text-[9.5px] lg:hidden">
                      <span className="flex items-center gap-1 text-humid-ink">
                        <Droplet className="size-2.5" />
                        {row.humidity ? `${Math.round(row.humidity.mean)}%` : DASH}
                      </span>
                      <span className="flex items-center gap-1 text-press-ink">
                        <Gauge className="size-2.5" />
                        {row.pressure ? formatValue(pressureSpec, row.pressure.mean) : DASH}
                      </span>
                      <span className="flex items-center gap-1 text-temp-ink">
                        <Thermometer className="size-2.5" />
                        {temp
                          ? `${formatValue(tempSpec, temp.min)}° – ${formatValue(tempSpec, temp.max)}°`
                          : DASH}
                      </span>
                    </div>
                  </li>
                )
              })}
            </ul>
          </>
        )}
      </motion.div>
    </motion.div>
  )
}
