import { motion, useReducedMotion } from 'framer-motion'

import { Eyebrow, LinkCard, surface, surfaceSm } from '../components/Card'
import { MetricChart } from '../components/MetricChart'
import { ArrowUpRight, Droplet, GlyphIcon, Menu, StationMark, TrendArrow } from '../components/icons'
import { useNetwork } from '../data/network'
import {
  METRICS,
  bandFor,
  clock,
  dateShort,
  dwellOf,
  formatDelta,
  formatValue,
  hourLabel,
  stationNote,
  statsOf,
  trendOf,
  type MetricSpec,
  type Point,
} from '../data/station'
import { rise, stagger } from '../lib/motion'
import { href } from '../lib/routes'
import { useWide } from '../lib/useWide'

type Props = {
  onMenu: () => void
}

/** One bar per bucket, tinted by the band it landed in. */
function BandBars({ points, spec, animate }: { points: Point[]; spec: MetricSpec; animate: boolean }) {
  const values = points.map((p) => p.mean)
  if (values.length === 0) {
    return <p className="mt-2 font-mono text-[9px] text-soft">No readings in the last 24 h.</p>
  }
  const lo = Math.min(...values)
  const hi = Math.max(...values)
  const span = hi - lo || 1

  return (
    <div className="mt-2.5 flex h-9 items-end gap-[2px]" aria-hidden>
      {values.map((value, i) => (
        <motion.span
          key={i}
          className="flex-1 origin-bottom rounded-[1.5px]"
          style={{
            height: `${22 + ((value - lo) / span) * 78}%`,
            backgroundColor: bandFor(spec, value).tone,
            opacity: i === values.length - 1 ? 1 : 0.6,
          }}
          initial={animate ? { scaleY: 0.15, opacity: 0 } : false}
          animate={{ scaleY: 1, opacity: i === values.length - 1 ? 1 : 0.6 }}
          transition={{ duration: 0.5, delay: 0.15 + i * 0.012, ease: [0.22, 1, 0.36, 1] }}
        />
      ))}
    </div>
  )
}

function StatChip({
  glyph,
  label,
  value,
  sub,
  accent,
}: {
  glyph: MetricSpec['glyph']
  label: string
  value: string
  sub: string
  accent: string
}) {
  return (
    <motion.div variants={rise} className={`${surfaceSm} px-2.5 py-2`}>
      <div className="flex items-center gap-1 text-soft">
        <GlyphIcon glyph={glyph} className="size-3" style={{ color: accent }} />
        <span className="font-mono text-[9px] tracking-[0.12em] uppercase">{label}</span>
      </div>
      <p className="nums font-display mt-1.5 text-[1.15rem] leading-none font-medium">{value}</p>
      <p className="mt-1 text-[0.65rem] leading-tight text-soft">{sub}</p>
    </motion.div>
  )
}

/** A metric no station can currently measure: say so instead of drawing a zero. */
function Unavailable({ note }: { note: string }) {
  return (
    <>
      <p className="nums mt-2 flex items-baseline gap-0.5">
        <span className="font-display text-[1.85rem] leading-none font-medium text-soft">—</span>
      </p>
      <p className="mt-1 text-[0.74rem] font-medium text-soft">Not reporting</p>
      <p className="mt-2.5 font-mono text-[9px] leading-tight text-soft">{note}</p>
    </>
  )
}

export function NowScreen({ onMenu }: Props) {
  const reduce = useReducedMotion()
  const play = !reduce
  const wide = useWide()
  const { snapshot, ranges } = useNetwork()

  const tempSpec = METRICS.temperature
  const humiditySpec = METRICS.humidity
  const pressureSpec = METRICS.pressure

  const day = ranges.day
  const tempPoints = day?.points.temperature ?? []
  const humidityPoints = day?.points.humidity ?? []
  const pressurePoints = day?.points.pressure ?? []

  const temp = snapshot?.metrics.temperature ?? null
  const humidity = snapshot?.metrics.humidity ?? null
  const pressure = snapshot?.metrics.pressure ?? null
  const network = snapshot?.network

  const tempBand = temp ? bandFor(tempSpec, temp.mean) : null
  const humidityBand = humidity ? bandFor(humiditySpec, humidity.mean) : null
  const pressureBand = pressure ? bandFor(pressureSpec, pressure.mean) : null

  const tempStats = statsOf(tempPoints)
  const pressureTrend = trendOf(pressurePoints, 'pressure')
  const humidityDwell = dwellOf(humiditySpec, humidityPoints)[0]

  // The last eight hours, one row per hour, with whichever metrics exist.
  const recentHours = [...new Set([...tempPoints, ...humidityPoints].map((p) => p.t))]
    .sort((a, b) => a - b)
    .slice(-8)
    .map((t) => ({
      t,
      temperature: tempPoints.find((p) => p.t === t),
      humidity: humidityPoints.find((p) => p.t === t),
    }))

  return (
    <motion.div variants={stagger} initial="hidden" animate="show" className="pb-6">
      <div className="lg:grid lg:grid-cols-[22rem_minmax(0,1fr)] lg:items-start lg:gap-6 lg:px-4 lg:pt-9">
        <div className="lg:sticky lg:top-5 lg:space-y-3">
          <motion.header
            variants={rise}
            className="relative overflow-hidden px-4 pt-[max(1.75rem,env(safe-area-inset-top))] pb-7 lg:rounded-[1.9rem] lg:px-6 lg:pt-9 lg:pb-8"
          >
            <div
              className="pointer-events-none absolute inset-0 -z-10 bg-[linear-gradient(180deg,#174c6b_0%,#24648a_32%,#3a7c9f_64%,#79aec4_86%,rgba(238,245,247,0)_100%)] lg:hidden"
              aria-hidden
            />
            <div
              className="pointer-events-none absolute inset-0 -z-10 hidden bg-[linear-gradient(168deg,#1d5679_0%,#2f7ba3_46%,#6ba7c1_100%)] lg:block"
              aria-hidden
            />
            <div
              className="pointer-events-none absolute inset-0 -z-10 bg-[linear-gradient(180deg,rgba(11,35,52,0.36)_0%,rgba(11,35,52,0.22)_70%,rgba(11,35,52,0)_95%)] lg:hidden"
              aria-hidden
            />

            <div className="flex items-start justify-between gap-3">
              <button
                type="button"
                onClick={onMenu}
                aria-label="Network details"
                className="grid size-9 place-items-center rounded-full bg-white/20 text-white ring-1 ring-white/25 backdrop-blur transition-colors hover:bg-white/30"
              >
                <Menu className="size-[1.1rem]" />
              </button>
              <div className="text-right">
                <p className="font-mono text-[10px] tracking-[0.14em] text-white/85 uppercase">
                  {snapshot?.recordedAt ? `As of ${dateShort(snapshot.recordedAt)}` : 'No reading yet'}
                </p>
                <p className="nums font-mono text-[11px] text-white">
                  {snapshot?.recordedAt ? clock(snapshot.recordedAt) : '—'}
                </p>
              </div>
            </div>

            <h1 className="sr-only">Weather now, network average</h1>
            <p className="mt-5 flex items-center gap-1.5 text-[0.85rem] font-semibold text-white">
              <StationMark className="size-[0.95rem]" />
              {network?.name ?? 'Weather Station Network'}
            </p>
            <p className="mt-0.5 text-[0.75rem] leading-snug text-white">
              {network
                ? `${network.stations_reporting} of ${network.stations} station${network.stations === 1 ? '' : 's'} reporting`
                : 'Loading stations…'}
            </p>

            <p className="nums font-display mt-5 flex items-start text-[5.4rem] leading-[0.76] font-medium tracking-[-0.05em] text-white lg:text-[6.8rem]">
              {temp ? Math.round(temp.mean) : '—'}
              <span className="mt-2.5 text-[1.85rem] leading-none font-normal tracking-normal text-white/85">
                °C
              </span>
            </p>

            <p className="mt-4 flex flex-wrap items-center gap-x-2 text-[0.92rem] font-medium text-white [text-shadow:0_1px_12px_rgba(9,28,42,0.4)]">
              <span>{tempBand?.name ?? 'No temperature'}</span>
              <span className="text-white/45">·</span>
              <span>{humidityBand ? humidityBand.name.toLowerCase() : 'no humidity'}</span>
              <span className="text-white/45">·</span>
              <span className="text-white/85">
                {pressure ? `pressure ${pressureTrend.word}` : 'no pressure'}
              </span>
            </p>
          </motion.header>

          <motion.dl
            variants={rise}
            className={`${surface} hidden p-4 lg:block lg:divide-y lg:divide-ink/8`}
          >
            {[
              ['Stations', network ? `${network.stations_reporting} of ${network.stations}` : '—'],
              ['Sensors', network?.sensors.join(' · ') ?? '—'],
              ['Sampling', network ? `${network.cadence_minutes} min` : '—'],
              ['Timezone', network?.timezone ?? '—'],
              [
                'Reading since',
                snapshot?.observingSince ? dateShort(snapshot.observingSince) : '—',
              ],
            ].map(([label, value]) => (
              <div
                key={label}
                className="flex items-baseline justify-between gap-4 py-2 first:pt-0 last:pb-0"
              >
                <dt className="text-[0.8rem] text-soft">{label}</dt>
                <dd className="nums font-mono text-[0.72rem] text-ink">{value}</dd>
              </div>
            ))}
          </motion.dl>
        </div>

        <div className="mt-3 space-y-3 px-4 lg:mt-0 lg:px-0">
          <div className="grid grid-cols-2 gap-3">
            <motion.div variants={rise}>
              <LinkCard to={href.metric('humidity', 'day')} label="Humidity detail" className="p-3.5">
                <div className="flex items-center justify-between">
                  <Eyebrow className="text-soft">Humidity</Eyebrow>
                  <Droplet className="size-3.5 text-humid" />
                </div>
                {humidity && humidityBand ? (
                  <>
                    <p className="nums mt-2 flex items-baseline gap-0.5">
                      <span className="font-display text-[1.85rem] leading-none font-medium">
                        {formatValue(humiditySpec, humidity.mean)}
                      </span>
                      <span className="text-[0.8rem] text-soft">%</span>
                    </p>
                    <p className="mt-1 text-[0.74rem] font-medium" style={{ color: humidityBand.ink }}>
                      {humidityBand.name}
                    </p>

                    <div className="mt-2.5 flex h-9 items-center">
                      <div className="relative h-[5px] w-full overflow-hidden rounded-full bg-ink/10">
                        <motion.span
                          className="absolute inset-y-0 left-0 rounded-full"
                          style={{ backgroundColor: humidityBand.tone }}
                          initial={play ? { width: 0 } : false}
                          animate={{ width: `${humidity.mean}%` }}
                          transition={{ duration: 0.8, delay: 0.25, ease: [0.22, 1, 0.36, 1] }}
                        />
                      </div>
                    </div>
                    <p className="mt-1.5 font-mono text-[9px] leading-tight text-soft">
                      {humidityDwell
                        ? `${Math.round(humidityDwell.share * 100)}% of the last 24 h`
                        : (stationNote(humidity.stations) || 'reporting')}
                    </p>
                  </>
                ) : (
                  <Unavailable note="No station reports humidity right now." />
                )}
              </LinkCard>
            </motion.div>

            <motion.div variants={rise}>
              <LinkCard to={href.metric('pressure', 'day')} label="Pressure detail" className="p-3.5">
                <div className="flex items-center justify-between">
                  <Eyebrow className="text-soft">Pressure</Eyebrow>
                  <span
                    className="grid size-5 place-items-center rounded-full text-white"
                    style={{
                      backgroundColor:
                        !pressureBand || pressureTrend.word === 'steady'
                          ? '#5b7280'
                          : pressureBand.tone,
                    }}
                  >
                    {pressure ? (
                      <TrendArrow up={pressureTrend.delta > 0} className="size-3" />
                    ) : (
                      <span className="-mt-0.5 text-[0.7rem] leading-none">–</span>
                    )}
                  </span>
                </div>
                {pressure && pressureBand ? (
                  <>
                    <p className="nums mt-2 flex items-baseline gap-1">
                      <span className="font-display text-[1.85rem] leading-none font-medium">
                        {formatValue(pressureSpec, pressure.mean)}
                      </span>
                      <span className="text-[0.7rem] text-soft">hPa</span>
                    </p>
                    <p className="mt-1 text-[0.74rem] font-medium" style={{ color: pressureBand.ink }}>
                      {pressureBand.name}
                    </p>

                    <BandBars points={pressurePoints} spec={pressureSpec} animate={play} />
                    <p className="mt-1.5 font-mono text-[9px] leading-tight text-soft">
                      {pressurePoints.length > 1
                        ? `${formatDelta(pressureSpec, pressureTrend.delta)} / 24 h`
                        : (stationNote(pressure.stations) || 'reporting')}
                    </p>
                  </>
                ) : (
                  <Unavailable note="The barometers are out of range or silent." />
                )}
              </LinkCard>
            </motion.div>
          </div>

          <motion.div variants={rise}>
            <LinkCard to={href.metric('temperature', 'day')} label="Temperature detail" className="p-3.5">
              <div className="flex items-baseline justify-between">
                <Eyebrow className="text-soft">Last 24 hours</Eyebrow>
                <p className="nums font-mono text-[10px] text-soft">
                  {tempStats
                    ? `${formatValue(tempSpec, tempStats.min)}° – ${formatValue(tempSpec, tempStats.max)}°`
                    : 'no readings'}
                </p>
              </div>
              <div className="mt-1">
                {tempPoints.length > 1 ? (
                  <MetricChart
                    points={tempPoints}
                    spec={tempSpec}
                    range="day"
                    height={wide ? 116 : 92}
                    width={wide ? 760 : 340}
                    compact
                    animate={play}
                  />
                ) : (
                  <p className="py-6 text-center font-mono text-[10px] text-soft">
                    Not enough readings to draw a curve.
                  </p>
                )}
              </div>
            </LinkCard>
          </motion.div>

          <div className="grid grid-cols-3 gap-2.5">
            <StatChip
              glyph="thermometer"
              label="Low"
              value={tempStats ? `${formatValue(tempSpec, tempStats.min)}°` : '—'}
              sub="last 24 h"
              accent={tempSpec.accent}
            />
            <StatChip
              glyph="thermometer"
              label="High"
              value={tempStats ? `${formatValue(tempSpec, tempStats.max)}°` : '—'}
              sub="last 24 h"
              accent={tempSpec.accent}
            />
            <StatChip
              glyph="gauge"
              label="Change"
              value={
                pressurePoints.length > 1
                  ? formatDelta(pressureSpec, pressureTrend.delta).replace(' hPa', '')
                  : '—'
              }
              sub={`hPa · ${pressurePoints.length > 1 ? pressureTrend.word : 'no trend'}`}
              accent={pressureSpec.accent}
            />
          </div>

          <motion.div variants={rise} className={`${surface} p-3.5`}>
            <div className="flex items-baseline justify-between">
              <Eyebrow className="text-soft">Last 8 hours</Eyebrow>
              <p className="font-mono text-[9px] text-soft">
                <span className="text-temp-ink">temp</span> ·{' '}
                <span className="text-humid-ink">humidity</span>
              </p>
            </div>
            {recentHours.length === 0 ? (
              <p className="mt-2 font-mono text-[9px] text-soft">Nothing reported in the last 8 h.</p>
            ) : (
              <div className="mt-2 flex justify-between gap-0.5">
                {recentHours.map((hour, i) => {
                  const isNow = i === recentHours.length - 1
                  return (
                    <motion.div
                      key={hour.t}
                      className="flex flex-1 flex-col items-center gap-1"
                      initial={play ? { opacity: 0, y: 6 } : false}
                      animate={{ opacity: 1, y: 0 }}
                      transition={{ duration: 0.35, delay: 0.3 + i * 0.035 }}
                    >
                      <span
                        className={`font-mono text-[9px] whitespace-nowrap ${
                          isNow ? 'font-medium text-ink' : 'text-soft'
                        }`}
                      >
                        {isNow ? 'Now' : hourLabel(hour.t)}
                      </span>
                      <span className="nums font-display text-[0.95rem] font-medium text-ink">
                        {hour.temperature ? `${Math.round(hour.temperature.mean)}°` : '—'}
                      </span>
                      <span className="nums font-mono text-[9px] text-humid-ink">
                        {hour.humidity ? `${Math.round(hour.humidity.mean)}%` : '—'}
                      </span>
                    </motion.div>
                  )
                })}
              </div>
            )}
          </motion.div>

          <motion.div variants={rise}>
            <LinkCard
              to={href.history('month')}
              label="History"
              className={`${surfaceSm} flex items-center justify-between px-4 py-3`}
            >
              <span>
                <span className="block text-[0.84rem] font-medium">30 days of readings</span>
                <span className="block font-mono text-[9px] tracking-[0.1em] text-soft uppercase">
                  Daily · history
                </span>
              </span>
              <ArrowUpRight className="size-4 text-soft" />
            </LinkCard>
          </motion.div>
        </div>
      </div>
    </motion.div>
  )
}
