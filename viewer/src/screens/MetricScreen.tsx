import { motion, useReducedMotion } from 'framer-motion'
import { Link, Navigate, useNavigate, useParams } from 'react-router-dom'

import { BandDwell } from '../components/BandDwell'
import { Card, Eyebrow, surface } from '../components/Card'
import { MetricChart } from '../components/MetricChart'
import { Segmented } from '../components/Segmented'
import { ArrowLeft, GlyphIcon } from '../components/icons'
import { useNetwork } from '../data/network'
import {
  METRICS,
  RANGES,
  bandFor,
  dateShort,
  formatDelta,
  formatValue,
  rangeSpec,
  statsOf,
  trendOf,
  type Metric,
  type RangeKey,
} from '../data/station'
import { rise, stagger } from '../lib/motion'
import { href } from '../lib/routes'
import { useWide } from '../lib/useWide'

const unitOf = (unit: string) => (unit === '%' ? '%' : ` ${unit}`)

export function MetricScreen() {
  const params = useParams<{ metric?: string; range?: string }>()
  const metric: Metric = (params.metric && params.metric in METRICS ? params.metric : 'temperature') as Metric
  const range: RangeKey = params.range === 'day' || params.range === 'month' ? params.range : 'week'

  const spec = METRICS[metric]
  const { ranges } = useNetwork()
  const data = ranges[range]
  const points = data?.points[metric] ?? []
  const stats = statsOf(points)
  // Below 1280 the chart column is narrow, so it keeps the phone-sized viewBox
  // instead of scaling the labels down.
  const chartWide = useWide('(min-width: 1280px)')
  const reduce = useReducedMotion()
  const navigate = useNavigate()

  if (!params.metric || !(params.metric in METRICS)) return <Navigate to={href.now} replace />

  if (!data) {
    return (
      <div className="px-4 pt-[max(1.75rem,env(safe-area-inset-top))] pb-6 lg:px-8 lg:pt-9">
        <p className="text-sm text-soft">Loading {spec.label.toLowerCase()}…</p>
      </div>
    )
  }

  const band = stats ? bandFor(spec, stats.last) : null
  const trend = trendOf(points, metric)
  const units = unitOf(spec.unit)
  const buckets = data.resolution === 'hourly' ? 'hours' : 'days'

  const rows: [string, string][] = stats
    ? [
        ['Lowest', `${formatValue(spec, stats.min)}${units}`],
        ['Highest', `${formatValue(spec, stats.max)}${units}`],
        ['Average', `${formatValue(spec, stats.mean)}${units}`],
        ['Change', formatDelta(spec, stats.change)],
      ]
    : []

  return (
    <motion.div
      variants={stagger}
      initial="hidden"
      animate="show"
      className="px-4 pt-[max(1.75rem,env(safe-area-inset-top))] pb-6 lg:px-8 lg:pt-9"
    >
      <motion.div variants={rise} className="flex items-center justify-between gap-3">
        <div className="flex min-w-0 items-center gap-3">
          <Link
            to={href.now}
            aria-label="Back to now"
            className="grid size-9 shrink-0 place-items-center rounded-full border border-white/80 bg-white/80 text-ink shadow-[0_6px_16px_-12px_rgba(14,36,48,0.5)] backdrop-blur transition-colors hover:bg-white"
          >
            <ArrowLeft className="size-[1.05rem]" />
          </Link>

          <h1 className="flex items-center gap-2 font-display text-[1.1rem] font-semibold tracking-[-0.01em] lg:hidden">
            <GlyphIcon glyph={spec.glyph} className="size-4" style={{ color: spec.accent }} />
            {spec.label}
          </h1>

          <p className="hidden items-center gap-2 font-display text-[1.4rem] font-semibold tracking-[-0.02em] lg:flex">
            <GlyphIcon
              glyph={spec.glyph}
              className="size-[1.15rem]"
              style={{ color: spec.accent }}
            />
            {spec.label}
            <span className="ml-2 font-sans text-[0.72rem] font-normal tracking-normal text-soft">
              {points.length > 0 ? `${points.length} ${buckets} across the network` : 'no readings in this range'}
            </span>
          </p>
        </div>

        <div className="hidden lg:block lg:w-[19rem]">
          <Segmented
            label="Range"
            size="sm"
            value={range}
            onChange={(next) => navigate(href.metric(metric, next))}
            options={RANGES.map((r) => ({ key: r.key, label: r.short }))}
          />
        </div>
      </motion.div>

      <motion.div variants={rise} className="mt-3 lg:hidden">
        <Segmented
          label="Range"
          size="sm"
          value={range}
          onChange={(next) => navigate(href.metric(metric, next))}
          options={RANGES.map((r) => ({ key: r.key, label: r.short }))}
        />
      </motion.div>

      {points.length === 0 || !stats || !band ? (
        <motion.div variants={rise} className="mt-4 lg:mt-8">
          <Card className="p-6">
            <p className="font-display text-[1.1rem] font-semibold">Nothing to show here yet</p>
            <p className="mt-2 max-w-[34rem] text-[0.86rem] leading-relaxed text-soft">
              No station has reported a plausible {spec.label.toLowerCase()} reading in this range.
              A sensor that fails a sanity check is left out rather than plotted as a spike, so this
              view stays empty until one of them recovers.
            </p>
            <Link
              to={href.now}
              className="mt-4 inline-flex items-center gap-1.5 font-mono text-[10px] tracking-[0.12em] text-ink uppercase underline decoration-ink/25 underline-offset-4"
            >
              Back to the live view
            </Link>
          </Card>
        </motion.div>
      ) : (
        <div className="mt-4 lg:mt-8 lg:grid lg:grid-cols-[23rem_minmax(0,1fr)] lg:items-start lg:gap-7">
          {/* value, verdict, numbers */}
          <div className="lg:col-start-1 lg:row-start-1">
            <motion.p
              variants={rise}
              className="nums font-display text-[3.6rem] leading-[0.92] font-medium tracking-[-0.045em] text-ink lg:text-[5.2rem]"
            >
              {formatValue(spec, stats.last)}
              <span className="ml-1 align-top text-[1.1rem] font-normal tracking-normal text-soft lg:text-[1.4rem]">
                {units}
              </span>
            </motion.p>

            <motion.p
              variants={rise}
              className="mt-3 flex flex-wrap items-baseline gap-x-2 font-display text-[1.05rem] font-medium"
            >
              <span style={{ color: band.ink }}>{band.name}</span>
              <span className="text-soft/50" aria-hidden>
                ·
              </span>
              <span className="font-sans text-[0.8rem] font-normal text-soft">
                {trend.word} {formatDelta(spec, trend.delta).replace(/^[+−±]/, '')} across the range
              </span>
            </motion.p>

            <motion.p
              variants={rise}
              className="mt-2 max-w-[34rem] text-[0.84rem] leading-relaxed text-soft lg:text-[0.9rem]"
            >
              {band.note}
            </motion.p>
          </div>

          {/* the chart owns the width */}
          <motion.div variants={rise} className="mt-5 lg:col-start-2 lg:row-span-3 lg:row-start-1 lg:mt-0">
            <Card className="p-3 lg:p-5">
              <div className="flex items-baseline justify-between px-1">
                <Eyebrow className="text-soft">
                  {data.resolution === 'hourly' ? 'Hourly' : 'Daily mean & range'}
                </Eyebrow>
                <span className="font-mono text-[9px] text-soft">
                  {rangeSpec(range).label} ·{' '}
                  {points[0] ? dateShort(points[0].t) : '—'} –{' '}
                  {points[points.length - 1] ? dateShort(points[points.length - 1].t) : '—'}
                </span>
              </div>
              <div className="mt-1">
                <MetricChart
                  points={points}
                  spec={spec}
                  range={range}
                  height={chartWide ? 380 : 210}
                  width={chartWide ? 680 : 340}
                  animate={!reduce}
                />
              </div>
            </Card>
          </motion.div>

          {/* band dwell */}
          <motion.div variants={rise} className="mt-3 lg:col-start-1 lg:row-start-2 lg:mt-6">
            <Card className="p-3.5 lg:p-4">
              <div className="flex items-baseline justify-between">
                <Eyebrow className="text-soft">Time in each band</Eyebrow>
                <span className="font-mono text-[9px] text-soft">
                  {RANGES.find((r) => r.key === range)?.label}
                </span>
              </div>
              <div className="mt-3">
                <BandDwell spec={spec} points={points} animate={!reduce} />
              </div>
            </Card>
          </motion.div>

          {/* numbers */}
          <motion.dl
            variants={rise}
            className={`${surface} mt-3 divide-y divide-ink/8 overflow-hidden lg:col-start-1 lg:row-start-3 lg:mt-3`}
          >
            {rows.map(([label, value]) => (
              <div key={label} className="flex items-baseline justify-between px-4 py-2.5">
                <dt className="text-[0.8rem] text-soft">{label}</dt>
                <dd className="nums font-mono text-[0.78rem] text-ink">{value}</dd>
              </div>
            ))}
          </motion.dl>
        </div>
      )}
    </motion.div>
  )
}
