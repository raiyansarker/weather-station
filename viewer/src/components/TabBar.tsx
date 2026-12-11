import { motion, useReducedMotion } from 'framer-motion'
import { NavLink, useLocation } from 'react-router-dom'

import { METRICS, type Metric } from '../data/station'
import { href, rangeOf } from '../lib/routes'
import { ClockBack, Droplet, Gauge, StationMark, Thermometer } from './icons'

const GLYPH = { temperature: Thermometer, humidity: Droplet, pressure: Gauge }
const ORDER: Metric[] = ['temperature', 'humidity', 'pressure']

const slot = 'group relative flex h-full items-center justify-center rounded-[1.1rem] focus-visible:outline-offset-[-3px]'
const disc = 'grid size-[2.45rem] place-items-center rounded-full transition-colors duration-200'

export function TabBar() {
  const reduce = useReducedMotion()
  const { pathname } = useLocation()
  // Tabs keep whatever range you were reading.
  const range = rangeOf(pathname, 'week')

  const tab = (key: Metric) => {
    const spec = METRICS[key]
    const Icon = GLYPH[key]
    return (
      <NavLink key={key} to={href.metric(key, range)} aria-label={spec.label} className={slot}>
        {({ isActive }) => (
          <span
            className={disc}
            style={isActive ? { backgroundColor: `${spec.accent}1a` } : undefined}
          >
            <Icon
              strokeWidth={1.6}
              className={`size-[1.4rem] transition-colors ${isActive ? '' : 'text-ink/40 group-hover:text-ink/65'}`}
              style={isActive ? { color: spec.accent } : undefined}
            />
          </span>
        )}
      </NavLink>
    )
  }

  return (
    <nav aria-label="Sections" className="fixed inset-x-0 bottom-0 z-30 lg:hidden">
      {/* Content slides under the bar, so it fades out instead of being sliced. */}
      <div
        aria-hidden
        className="pointer-events-none absolute inset-x-0 bottom-0 h-32 bg-[linear-gradient(180deg,rgba(240,247,250,0)_0%,rgba(240,247,250,0.55)_38%,rgba(240,247,250,0.95)_78%,#f0f7fa_100%)]"
      />

      <div className="relative mx-auto w-full max-w-[26rem] px-4 pb-[max(0.65rem,env(safe-area-inset-bottom))] lg:max-w-[34rem]">
        <div className="grid h-[3.75rem] grid-cols-5 items-center rounded-full bg-white/92 shadow-[0_12px_30px_-14px_rgba(14,36,48,0.32)] ring-1 ring-ink/[0.06] backdrop-blur-2xl">
          {tab(ORDER[0])}
          {tab(ORDER[1])}

          <NavLink to={href.now} aria-label="Now" className="grid h-full place-items-center rounded-[1.1rem] focus-visible:outline-offset-[-3px]">
            {({ isActive }) => (
              <motion.span
                whileTap={reduce ? undefined : { scale: 0.94 }}
                animate={{ scale: isActive ? 1 : 0.96 }}
                transition={{ duration: 0.25, ease: [0.22, 1, 0.36, 1] }}
                className="grid size-[2.85rem] place-items-center rounded-full bg-ink text-white shadow-[0_8px_18px_-6px_rgba(14,36,48,0.6)] ring-[3px] ring-white"
              >
                <StationMark strokeWidth={1.5} className="size-[1.4rem]" />
                <span className="sr-only">{isActive ? 'Now, current' : 'Now'}</span>
              </motion.span>
            )}
          </NavLink>

          {tab(ORDER[2])}

          <NavLink to={href.history(range)} aria-label="History" className={slot}>
            {({ isActive }) => (
              <span
                className={disc}
                style={isActive ? { backgroundColor: 'rgba(14,36,48,0.07)' } : undefined}
              >
                <ClockBack
                  strokeWidth={1.6}
                  className={`size-[1.4rem] transition-colors ${
                    isActive ? 'text-ink' : 'text-ink/40 group-hover:text-ink/65'
                  }`}
                />
              </span>
            )}
          </NavLink>
        </div>
      </div>
    </nav>
  )
}
