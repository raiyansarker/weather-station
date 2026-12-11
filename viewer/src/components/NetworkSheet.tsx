import { AnimatePresence, motion } from 'framer-motion'
import { useEffect } from 'react'

import { Close } from './icons'
import { useNetwork } from '../data/network'
import { METRICS, clock, dateShort, formatValue, stationNote } from '../data/station'

type Props = {
  open: boolean
  onClose: () => void
}

/**
 * What the numbers are and where they come from. The API publishes an aggregate
 * across every station and never a device identity, so this sheet can only
 * describe the network: how many stations exist, how many are reporting, and
 * which metrics each of them can currently measure.
 */
export function NetworkSheet({ open, onClose }: Props) {
  const { snapshot } = useNetwork()

  useEffect(() => {
    if (!open) return
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') onClose()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [open, onClose])

  const network = snapshot?.network
  const rows: [string, string][] = network
    ? [
        ['Stations', `${network.stations_reporting} of ${network.stations} reporting`],
        ['Sensors', network.sensors.join(' · ')],
        ['Sampling', `nominal ${network.cadence_minutes} min`],
        ['Timezone', network.timezone],
        [
          'Reading since',
          snapshot?.observingSince ? dateShort(snapshot.observingSince) : 'no data yet',
        ],
      ]
    : []

  return (
    <AnimatePresence>
      {open && (
        <motion.div
          className="fixed inset-0 z-40 flex items-end justify-center sm:items-center"
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={{ opacity: 0 }}
          transition={{ duration: 0.2 }}
        >
          <button
            type="button"
            aria-label="Close network details"
            onClick={onClose}
            className="absolute inset-0 bg-ink/35 backdrop-blur-[3px]"
          />
          <motion.div
            role="dialog"
            aria-modal="true"
            aria-labelledby="network-sheet-title"
            initial={{ y: 24, opacity: 0 }}
            animate={{ y: 0, opacity: 1 }}
            exit={{ y: 18, opacity: 0 }}
            transition={{ duration: 0.26, ease: [0.22, 1, 0.36, 1] }}
            className="relative m-3 w-full max-w-[26rem] rounded-[1.6rem] border border-white/70 bg-white/92 p-5 shadow-[0_30px_60px_-30px_rgba(14,36,48,0.7)] backdrop-blur-xl"
          >
            <div className="flex items-start justify-between gap-4">
              <div>
                <p className="font-mono text-[10px] tracking-[0.16em] text-soft uppercase">
                  Network
                </p>
                <h2 id="network-sheet-title" className="mt-1 text-xl font-semibold tracking-tight">
                  {network?.name ?? 'Weather Station Network'}
                </h2>
                <p className="text-sm text-soft">
                  Averages across every station that is reporting.
                </p>
              </div>
              <button
                type="button"
                onClick={onClose}
                aria-label="Close"
                className="grid size-8 shrink-0 place-items-center rounded-full bg-ink/5 text-ink/60 transition-colors hover:bg-ink/10 hover:text-ink"
              >
                <Close className="size-4" />
              </button>
            </div>

            {network ? (
              <>
                <dl className="mt-5 grid gap-2.5">
                  {rows.map(([label, value]) => (
                    <div
                      key={label}
                      className="flex items-baseline justify-between gap-4 border-b border-ink/8 pb-2 last:border-0"
                    >
                      <dt className="text-sm text-soft">{label}</dt>
                      <dd className="nums font-mono text-[0.78rem] text-ink">{value}</dd>
                    </div>
                  ))}
                </dl>

                <ul className="mt-4 grid gap-2">
                  {(['temperature', 'humidity', 'pressure'] as const).map((key) => {
                    const spec = METRICS[key]
                    const stat = snapshot?.metrics[key]
                    return (
                      <li
                        key={key}
                        className="flex items-baseline justify-between gap-4 rounded-xl bg-ink/4 px-3 py-2"
                      >
                        <span className="text-[0.8rem] text-soft">{spec.label}</span>
                        <span className="nums font-mono text-[0.76rem] text-ink">
                          {stat
                            ? [
                                `${formatValue(spec, stat.mean)}${spec.unit === '%' ? '%' : ` ${spec.unit}`}`,
                                stationNote(stat.stations),
                              ]
                                .filter(Boolean)
                                .join(' · ')
                            : 'not reporting'}
                        </span>
                      </li>
                    )
                  })}
                </ul>

                <p className="mt-4 rounded-xl bg-ink/4 p-3 text-[0.78rem] leading-relaxed text-soft">
                  {snapshot?.recordedAt ? (
                    <>
                      Newest reading at{' '}
                      <span className="nums font-mono text-ink">{clock(snapshot.recordedAt)}</span>
                      {snapshot.stale ? ', and nobody has reported since.' : '.'}
                    </>
                  ) : (
                    'No station has reported a usable reading recently.'
                  )}{' '}
                  Readings are averaged per station, so a station that samples more often does not
                  dominate.
                </p>
              </>
            ) : (
              <p className="mt-5 text-sm text-soft">Loading network details…</p>
            )}
          </motion.div>
        </motion.div>
      )}
    </AnimatePresence>
  )
}
