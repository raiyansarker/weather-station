import { motion } from 'framer-motion'
import { NavLink, useLocation } from 'react-router-dom'

import { METRICS, type Metric } from '../data/station'
import { href, rangeOf } from '../lib/routes'
import { ClockBack, Droplet, Gauge, StationMark, Thermometer } from './icons'

const GLYPH = { temperature: Thermometer, humidity: Droplet, pressure: Gauge }

type Item = { key: 'now' | 'history' | Metric; to: string; label: string; accent: string }

/**
 * Desktop navigation: a floating rail down the left edge, icon only, vertically
 * centred — the bottom bar stood on its end.
 */
export function SideNav() {
  const { pathname } = useLocation()
  // The rail keeps whatever range you were reading.
  const range = rangeOf(pathname, 'week')

  const items: Item[] = [
    { key: 'now', to: href.now, label: 'Now', accent: '#0e2430' },
    ...(['temperature', 'humidity', 'pressure'] as Metric[]).map((key) => ({
      key,
      to: href.metric(key, range),
      label: METRICS[key].label,
      accent: METRICS[key].accent,
    })),
    { key: 'history', to: href.history(range), label: 'History', accent: '#0e2430' },
  ]

  return (
    <nav
      aria-label="Sections"
      className="fixed top-1/2 left-4 z-30 hidden -translate-y-1/2 flex-col items-center gap-1 rounded-full bg-white/92 p-1.5 shadow-[0_12px_30px_-14px_rgba(14,36,48,0.32)] ring-1 ring-ink/[0.06] backdrop-blur-2xl lg:flex"
    >
      {items.map((item) => {
        const Icon =
          item.key === 'now' ? StationMark : item.key === 'history' ? ClockBack : GLYPH[item.key]

        return (
          <NavLink
            key={item.key}
            to={item.to}
            end={item.key === 'now' || item.key === 'history'}
            aria-label={item.label}
            title={item.label}
            className="group relative grid size-[2.75rem] place-items-center rounded-full focus-visible:outline-offset-0"
          >
            {({ isActive }) => (
              <>
                {isActive && (
                  <motion.span
                    layoutId="rail-active"
                    className="absolute inset-0 rounded-full"
                    style={{ backgroundColor: `${item.accent}1a` }}
                    transition={{ type: 'spring', stiffness: 480, damping: 40 }}
                  />
                )}
                <Icon
                  strokeWidth={1.6}
                  className={`relative size-[1.3rem] transition-colors ${
                    isActive ? '' : 'text-ink/40 group-hover:text-ink/70'
                  }`}
                  style={isActive ? { color: item.accent } : undefined}
                />
              </>
            )}
          </NavLink>
        )
      })}
    </nav>
  )
}
