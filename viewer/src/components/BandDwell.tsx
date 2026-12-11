import { motion, useReducedMotion } from 'framer-motion'

import type { MetricSpec, Point } from '../data/station'
import { dwellOf } from '../data/station'
import { EASE } from '../lib/motion'

type Props = {
  spec: MetricSpec
  points: Point[]
  animate?: boolean
}

/**
 * Share of the range spent in each band, as one bar. The chart shows when a
 * value crossed a threshold; this shows how long it stayed there.
 */
export function BandDwell({ spec, points, animate = true }: Props) {
  const reduce = useReducedMotion()
  const dwell = dwellOf(spec, points)

  if (dwell.length === 0) {
    return (
      <p className="font-mono text-[10px] text-soft">
        No readings in this range, so there is nothing to divide into bands.
      </p>
    )
  }

  const summary = dwell.map((d) => `${d.band.name} ${Math.round(d.share * 100)}%`).join(', ')

  return (
    <div>
      <div
        className="flex h-2 w-full gap-[2px] overflow-hidden rounded-full bg-ink/5"
        role="img"
        aria-label={`Time spent in each band: ${summary}`}
      >
        {dwell.map((d, i) => (
          <motion.span
            key={d.band.name}
            className="first:rounded-l-full last:rounded-r-full"
            style={{ backgroundColor: d.band.tone }}
            initial={animate && !reduce ? { width: 0 } : false}
            animate={{ width: `${d.share * 100}%` }}
            transition={{ duration: 0.7, ease: EASE, delay: animate && !reduce ? 0.1 + i * 0.07 : 0 }}
          />
        ))}
      </div>
      <ul className="mt-2.5 flex flex-wrap gap-x-4 gap-y-1.5">
        {dwell.map((d) => (
          <li key={d.band.name} className="flex items-center gap-1.5 font-mono text-[10px] text-soft">
            <span
              className="size-1.5 rounded-full"
              style={{ backgroundColor: d.band.tone }}
              aria-hidden
            />
            <span className="text-ink/80">{d.band.name}</span>
            <span className="nums">{Math.round(d.share * 100)}%</span>
          </li>
        ))}
      </ul>
    </div>
  )
}
