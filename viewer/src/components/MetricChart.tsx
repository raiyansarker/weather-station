import { motion, useReducedMotion } from 'framer-motion'
import { useId, useMemo, useRef, useState } from 'react'

import type { MetricSpec, Point, RangeKey } from '../data/station'
import { axisLabel, dateShort, dayShort, formatValue, hourLabel, withUnit } from '../data/station'
import { EASE } from '../lib/motion'

type Props = {
  /** One point per bucket for a single metric. Never spans two metrics. */
  points: Point[]
  spec: MetricSpec
  range: RangeKey
  height?: number
  /** Sparkline mode: no axes, no band guides, no ticks, no pointer handling. */
  compact?: boolean
  /** viewBox width; keep it near the rendered width so the curve is not stretched. */
  width?: number
  /** Draw the line in. Off for reduced motion. */
  animate?: boolean
}

const DEFAULT_WIDTH = 340

function curve(points: [number, number][]): string {
  if (points.length === 0) return ''
  if (points.length === 1) return `M${points[0][0]} ${points[0][1]}`
  let d = `M${points[0][0].toFixed(2)} ${points[0][1].toFixed(2)}`
  for (let i = 0; i < points.length - 1; i += 1) {
    const p0 = points[i - 1] ?? points[i]
    const p1 = points[i]
    const p2 = points[i + 1]
    const p3 = points[i + 2] ?? p2
    const c1x = p1[0] + (p2[0] - p0[0]) / 6
    const c1y = p1[1] + (p2[1] - p0[1]) / 6
    const c2x = p2[0] - (p3[0] - p1[0]) / 6
    const c2y = p2[1] - (p3[1] - p1[1]) / 6
    d += ` C${c1x.toFixed(2)} ${c1y.toFixed(2)} ${c2x.toFixed(2)} ${c2y.toFixed(2)} ${p2[0].toFixed(2)} ${p2[1].toFixed(2)}`
  }
  return d
}

/** Evenly spaced round numbers across the domain, the way a real axis ticks. */
function niceTicks(min: number, max: number, count = 4): number[] {
  const span = max - min
  if (!Number.isFinite(span) || span <= 0) return []
  const raw = span / count
  const magnitude = 10 ** Math.floor(Math.log10(raw))
  const normalised = raw / magnitude
  const step = (normalised >= 5 ? 5 : normalised >= 2 ? 2 : 1) * magnitude
  const ticks: number[] = []
  for (let value = Math.ceil(min / step) * step; value <= max; value += step) {
    ticks.push(Number(value.toFixed(6)))
  }
  return ticks
}

const decimalsFor = (step: number) => (step >= 1 ? 0 : Math.min(2, Math.ceil(-Math.log10(step))))

export function MetricChart({
  points,
  spec,
  range,
  height = 170,
  compact = false,
  animate = true,
  width = DEFAULT_WIDTH,
}: Props) {
  const W = width
  const uid = useId().replace(/[^a-zA-Z0-9]/g, '')
  const reduce = useReducedMotion()
  const play = animate && !reduce
  const daily = !compact && range !== 'day'
  const interactive = !compact

  // Which point the pointer (or the keyboard) is on, as an index into `points`.
  const [active, setActive] = useState<number | null>(null)
  // A finger has no hover-out, so a touch readout stays until the next touch.
  const touched = useRef(false)

  const model = useMemo(() => {
    const values = points.length ? points.flatMap((p) => [p.min, p.max]) : [0, 1]
    const lo = Math.min(...values)
    const hi = Math.max(...values)
    const pad = (hi - lo) * 0.18 || 0.8
    const min = lo - pad
    const max = hi + pad

    const padL = compact ? 3 : 32
    const padR = compact ? 3 : 10
    const padT = compact ? 6 : 16
    const padB = compact ? 5 : 24
    const plotH = height - padT - padB
    const plotW = W - padL - padR

    const yOf = (v: number) => padT + (1 - (v - min) / (max - min)) * plotH
    const xOf = (i: number) =>
      padL + (points.length === 1 ? plotW / 2 : (i / (points.length - 1)) * plotW)

    const line = curve(points.map((p, i) => [xOf(i), yOf(p.mean)]))
    const area = `${line} L${xOf(points.length - 1).toFixed(2)} ${(height - padB).toFixed(2)} L${xOf(0).toFixed(2)} ${(height - padB).toFixed(2)} Z`

    // Each day's own span, as a whisker behind the mean line.
    const whiskers = daily
      ? points.map((p, i) => ({
          x: xOf(i),
          top: yOf(p.max),
          bottom: yOf(p.min),
        }))
      : []

    /** Band stripes and the colour run of the stroke, both clipped to the domain. */
    const segments: { yTop: number; yBottom: number; tone: string }[] = []
    let edge = -Infinity
    for (const band of spec.bands) {
      const top = Math.min(band.max, max)
      const bottom = Math.max(edge, min)
      edge = band.max
      if (top <= bottom) continue
      segments.push({ yTop: yOf(top), yBottom: yOf(bottom), tone: band.tone })
    }
    const stripes = segments.map((s) => ({
      y: s.yTop,
      h: s.yBottom - s.yTop,
      tone: s.tone,
    }))
    // Gradient stops must run top to bottom, i.e. from the highest value down.
    const stops = segments
      .slice()
      .reverse()
      .flatMap((s) => [
        { offset: s.yTop, tone: s.tone },
        { offset: s.yBottom, tone: s.tone },
      ])

    const thresholds = spec.bands
      .slice(0, -1)
      .filter((b) => b.max < max && b.max > min)
      .map((b) => ({ y: yOf(b.max), value: b.max }))

    // Value axis: round numbers, plus the step so labels get the right precision.
    const tickValues = niceTicks(min, max, compact ? 3 : 4)
    const tickStep = tickValues.length > 1 ? tickValues[1] - tickValues[0] : (max - min) / 4 || 1
    const gridlines = tickValues
      .map((value) => ({ value, y: yOf(value) }))
      .filter((g) => g.y > padT + 6 && g.y < height - padB - 9)
    const valueAt = (value: number) => value.toFixed(decimalsFor(tickStep))

    const labelAt = (t: number) => {
      if (!daily) return axisLabel(t, range)
      // Six days apart always lands on the same weekday, so a month gets dates.
      return range === 'month' ? dateShort(t) : dayShort(t)
    }
    const step = daily ? Math.max(1, Math.ceil(points.length / 5)) : 0
    const tickIndices = daily
      ? points.map((_, i) => i).filter((i) => i % step === 0)
      : [0, 0.25, 0.5, 0.75].map((f) => Math.round(f * (points.length - 1)))

    const ticks = tickIndices
      .filter((i) => points[i])
      .map((i) => {
        const anchor: 'start' | 'middle' = i === 0 ? 'start' : 'middle'
        return { x: xOf(i), text: labelAt(points[i].t), anchor }
      })

    return {
      points,
      xs: points.map((_, i) => xOf(i)),
      line,
      area,
      whiskers,
      stripes,
      stops,
      thresholds,
      gridlines,
      valueAt,
      ticks,
      nowX: xOf(points.length - 1),
      nowY: yOf(points[points.length - 1].mean),
      padL,
      padR,
      padT,
      plotH,
      yOf,
      baseline: height - padB,
    }
  }, [points, spec, range, height, compact, daily, W])

  const labelSize = 8.5
  const axisMono = { fontSize: labelSize, fontFamily: 'DM Mono, monospace' }
  const playKey = `${range}-${points.length}-${height}`

  /** Nearest point to a client x, in viewBox space. */
  const pointAt = (clientX: number, target: SVGSVGElement) => {
    const box = target.getBoundingClientRect()
    const x = ((clientX - box.left) / box.width) * W
    let best = 0
    let bestDistance = Infinity
    model.xs.forEach((px, i) => {
      const distance = Math.abs(px - x)
      if (distance < bestDistance) {
        bestDistance = distance
        best = i
      }
    })
    return best
  }

  const stepCursor = (delta: number | 'start' | 'end') => {
    setActive((current) => {
      const last = model.points.length - 1
      if (delta === 'start') return 0
      if (delta === 'end') return last
      const from = current ?? last
      return Math.min(last, Math.max(0, from + delta))
    })
  }

  const focus = active !== null ? model.points[active] : null
  const focusX = active !== null ? model.xs[active] : 0

  const hover = useMemo(() => {
    if (!focus || active === null) return null
    const x = focusX
    const y = model.yOf(focus.mean)
    const boxW = daily ? 116 : 96
    const boxH = daily ? 58 : 44
    const boxX = Math.min(Math.max(x - boxW / 2, 2), W - boxW - 2)
    const above = y - boxH - 12
    const boxY = above < 2 ? Math.min(y + 14, height - boxH - 2) : above
    const when = daily
      ? `${dayShort(focus.t)} · ${dateShort(focus.t)}`
      : `${dayShort(focus.t)} · ${hourLabel(focus.t)}`
    return {
      x,
      y,
      top: model.yOf(focus.max),
      bottom: model.yOf(focus.min),
      boxW,
      boxH,
      boxX,
      boxY,
      when,
      value: withUnit(spec, focus.mean),
      span: daily ? `H ${formatValue(spec, focus.max)}  L ${formatValue(spec, focus.min)}` : null,
      textX: boxX + 9,
      connectorX: Math.min(Math.max(x, boxX + 8), boxX + boxW - 8),
    }
  }, [active, daily, focus, focusX, height, model, spec, W])

  return (
    <>
      <svg
        viewBox={`0 0 ${W} ${height}`}
        className={`block h-auto w-full overflow-visible ${
          interactive
            ? 'cursor-crosshair touch-pan-y rounded-lg outline-none focus-visible:ring-2 focus-visible:ring-ink/25 focus-visible:ring-offset-2'
            : ''
        }`}
        role="img"
        tabIndex={interactive ? 0 : undefined}
        aria-label={`${spec.label} ${daily ? 'daily mean and range' : 'hourly'} over the selected range${
          interactive ? '. Use the arrow keys to inspect individual values.' : ''
        }`}
        onPointerMove={
          interactive
            ? (e) => {
                touched.current = e.pointerType === 'touch'
                setActive(pointAt(e.clientX, e.currentTarget))
              }
            : undefined
        }
        onPointerDown={
          interactive
            ? (e) => {
                touched.current = e.pointerType === 'touch'
                setActive(pointAt(e.clientX, e.currentTarget))
              }
            : undefined
        }
        onPointerLeave={
          interactive
            ? () => {
                if (!touched.current) setActive(null)
              }
            : undefined
        }
        onPointerUp={
          interactive
            ? () => {
                if (!touched.current) setActive(null)
              }
            : undefined
        }
        onPointerCancel={interactive ? () => setActive(null) : undefined}
        onFocus={interactive ? () => stepCursor('end') : undefined}
        onBlur={interactive ? () => setActive(null) : undefined}
        onKeyDown={
          interactive
            ? (e) => {
                if (e.key === 'ArrowRight' || e.key === 'ArrowUp') {
                  e.preventDefault()
                  stepCursor(1)
                } else if (e.key === 'ArrowLeft' || e.key === 'ArrowDown') {
                  e.preventDefault()
                  stepCursor(-1)
                } else if (e.key === 'Home') {
                  e.preventDefault()
                  stepCursor('start')
                } else if (e.key === 'End') {
                  e.preventDefault()
                  stepCursor('end')
                } else if (e.key === 'Escape') {
                  setActive(null)
                }
              }
            : undefined
        }
      >
        <defs>
          <linearGradient
            id={`stroke-${uid}`}
            gradientUnits="userSpaceOnUse"
            x1="0"
            y1={model.padT}
            x2="0"
            y2={model.padT + model.plotH}
          >
            {model.stops.map((s, i) => (
              <stop
                key={i}
                offset={`${((s.offset - model.padT) / model.plotH) * 100}%`}
                stopColor={s.tone}
              />
            ))}
          </linearGradient>
          <linearGradient id={`fill-${uid}`} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#0e2430" stopOpacity={compact ? 0.045 : 0.05} />
            <stop offset="100%" stopColor="#0e2430" stopOpacity="0" />
          </linearGradient>
        </defs>

        {!compact && (
          <motion.g
            initial={play ? { opacity: 0 } : false}
            animate={{ opacity: 1 }}
            transition={{ duration: 0.5, ease: EASE }}
          >
            {model.stripes.map((s, i) => (
              <rect key={i} x="0" y={s.y} width={W} height={s.h} fill={s.tone} opacity="0.1" />
            ))}

            {/* value axis */}
            {model.gridlines.map((g) => (
              <g key={g.value}>
                <line
                  x1={model.padL}
                  x2={W - model.padR}
                  y1={g.y}
                  y2={g.y}
                  stroke="#0e2430"
                  strokeOpacity="0.07"
                  strokeWidth="0.8"
                />
                <text
                  x={model.padL - 6}
                  y={g.y + 3}
                  textAnchor="end"
                  fill="#86949c"
                  style={axisMono}
                >
                  {model.valueAt(g.value)}
                </text>
              </g>
            ))}

            {model.thresholds.map((t) => (
              <line
                key={t.value}
                x1={model.padL}
                x2={W - model.padR}
                y1={t.y}
                y2={t.y}
                stroke="#0e2430"
                strokeOpacity="0.13"
                strokeWidth="0.75"
                strokeDasharray="2 3"
              />
            ))}

            {/* the frame that makes it read as a plot rather than a floating line */}
            <line
              x1={model.padL}
              x2={W - model.padR}
              y1={model.baseline}
              y2={model.baseline}
              stroke="#0e2430"
              strokeOpacity="0.12"
              strokeWidth="1"
            />
          </motion.g>
        )}

        {model.whiskers.map((w, i) => (
          <motion.line
            key={i}
            x1={w.x}
            x2={w.x}
            y1={w.top}
            y2={w.bottom}
            stroke="#0e2430"
            strokeOpacity="0.18"
            strokeWidth="3"
            strokeLinecap="round"
            initial={play ? { opacity: 0, scaleY: 0.6 } : false}
            animate={{ opacity: 1, scaleY: 1 }}
            transition={{ duration: 0.4, ease: EASE, delay: 0.08 + i * 0.02 }}
            style={{ transformBox: 'fill-box', transformOrigin: 'center' }}
          />
        ))}

        <motion.path
          key={`area-${playKey}`}
          d={model.area}
          fill={`url(#fill-${uid})`}
          initial={play ? { opacity: 0 } : false}
          animate={{ opacity: 1 }}
          transition={{ duration: 0.6, ease: EASE, delay: play ? 0.35 : 0 }}
        />

        <motion.path
          key={`line-${playKey}`}
          d={model.line}
          fill="none"
          stroke={`url(#stroke-${uid})`}
          strokeWidth={compact ? 2 : 2.2}
          strokeLinecap="round"
          strokeLinejoin="round"
          initial={play ? { pathLength: 0 } : false}
          animate={{ pathLength: 1 }}
          transition={{
            duration: compact ? 1.1 : 1.3,
            ease: [0.35, 0.9, 0.3, 1],
          }}
        />

        {!compact && (
          <motion.g
            initial={play ? { opacity: 0 } : false}
            animate={{ opacity: 1 }}
            transition={{ duration: 0.35, delay: play ? 1.05 : 0 }}
          >
            <line
              x1={model.nowX}
              x2={model.nowX}
              y1={model.padT - 2}
              y2={model.baseline}
              stroke="#0e2430"
              strokeOpacity="0.28"
              strokeWidth="0.9"
              strokeDasharray="3 3"
            />
            <circle cx={model.nowX} cy={model.nowY} r="5.5" fill="#0e2430" opacity="0.14" />
            <circle cx={model.nowX} cy={model.nowY} r="2.6" fill="#0e2430" />
            <text
              x={model.nowX - 4}
              y={model.padT - 5}
              textAnchor="end"
              fill="#0e2430"
              fillOpacity="0.55"
              style={{ ...axisMono, letterSpacing: '0.12em' }}
            >
              NOW
            </text>
          </motion.g>
        )}

        {compact && (
          <motion.circle
            cx={model.nowX}
            cy={model.nowY}
            r="2.8"
            fill={spec.accent}
            initial={play ? { r: 0 } : false}
            animate={{ r: 2.8 }}
            transition={{ duration: 0.3, delay: play ? 1 : 0 }}
          />
        )}

        {!compact &&
          model.ticks.map((t, i) => (
            <motion.text
              key={`${t.text}-${i}`}
              x={t.x}
              y={height - 6}
              textAnchor={t.anchor}
              fill="#5b7280"
              style={{ fontSize: 9.5, fontFamily: 'DM Mono, monospace' }}
              initial={play ? { opacity: 0 } : false}
              animate={{ opacity: 1 }}
              transition={{ duration: 0.4, delay: play ? 0.5 : 0 }}
            >
              {t.text}
            </motion.text>
          ))}

        {/* the readout: crosshair, marked point, and a value card */}
        {interactive && hover && (
          <g pointerEvents="none">
            <line
              x1={hover.x}
              x2={hover.x}
              y1={model.padT}
              y2={model.baseline}
              stroke="#0e2430"
              strokeOpacity="0.3"
              strokeWidth="1"
            />
            {daily && (
              <line
                x1={hover.x}
                x2={hover.x}
                y1={hover.top}
                y2={hover.bottom}
                stroke="#0e2430"
                strokeOpacity="0.5"
                strokeWidth="1.5"
                strokeLinecap="round"
              />
            )}
            <circle cx={hover.x} cy={hover.y} r="6" fill="#ffffff" opacity="0.75" />
            <circle
              cx={hover.x}
              cy={hover.y}
              r="3.4"
              fill="#ffffff"
              stroke="#0e2430"
              strokeWidth="1.8"
            />

            <g>
              <line
                x1={hover.x}
                y1={hover.y}
                x2={hover.connectorX}
                y2={hover.boxY + (hover.boxY < hover.y ? hover.boxH : 0)}
                stroke="#0e2430"
                strokeOpacity="0.16"
                strokeWidth="0.9"
              />
              <rect
                x={hover.boxX}
                y={hover.boxY}
                width={hover.boxW}
                height={hover.boxH}
                rx="8"
                fill="#ffffff"
                fillOpacity="0.98"
                stroke="#0e2430"
                strokeOpacity="0.1"
              />
              <text
                x={hover.textX}
                y={hover.boxY + 15}
                fill="#6b7a85"
                style={{
                  fontSize: 7.5,
                  fontFamily: 'DM Mono, monospace',
                  letterSpacing: '0.08em',
                  textTransform: 'uppercase',
                }}
              >
                {hover.when}
              </text>
              <text
                x={hover.textX}
                y={hover.boxY + (daily ? 33 : 34)}
                fill="#0e2430"
                style={{
                  fontSize: daily ? 13 : 14,
                  fontFamily: 'Bricolage Grotesque, sans-serif',
                  fontWeight: 600,
                }}
              >
                {hover.value}
              </text>
              {hover.span && (
                <text
                  x={hover.textX}
                  y={hover.boxY + 48}
                  fill="#86949c"
                  style={{
                    fontSize: 7.5,
                    fontFamily: 'DM Mono, monospace',
                    letterSpacing: '0.06em',
                  }}
                >
                  {hover.span}
                </text>
              )}
            </g>
          </g>
        )}
      </svg>

      {interactive && (
        <span aria-live="polite" className="sr-only">
          {hover ? `${hover.when}: ${hover.value}${hover.span ? ` range ${hover.span}` : ''}` : ''}
        </span>
      )}
    </>
  )
}
