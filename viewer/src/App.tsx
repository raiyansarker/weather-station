import { AnimatePresence, motion, useReducedMotion } from 'framer-motion'
import { useEffect, useState } from 'react'
import { Navigate, Route, Routes, useLocation } from 'react-router-dom'

import { NetworkSheet } from './components/NetworkSheet'
import { SideNav } from './components/SideNav'
import { TabBar } from './components/TabBar'
import { NetworkProvider } from './data/NetworkProvider'
import { useNetwork } from './data/network'
import { pageMotion } from './lib/motion'
import { basePath, directionBetween, screenOf } from './lib/routes'
import { HistoryScreen } from './screens/HistoryScreen'
import { MetricScreen } from './screens/MetricScreen'
import { NowScreen } from './screens/NowScreen'

/** The feed is the app: nothing renders until the first read lands. */
function Gate({ children }: { children: React.ReactNode }) {
  const { status, error, refresh, loading } = useNetwork()

  if (status === 'error') {
    return (
      <div className="px-4 pt-[max(1.75rem,env(safe-area-inset-top))] pb-6 lg:px-8 lg:pt-9">
        <div className="mx-auto max-w-[26rem] rounded-[1.4rem] border border-white/70 bg-white/85 p-6 shadow-[0_20px_50px_-30px_rgba(14,36,48,0.6)] backdrop-blur">
          <p className="font-mono text-[10px] tracking-[0.16em] text-soft uppercase">Offline</p>
          <h1 className="mt-1.5 font-display text-[1.5rem] leading-tight font-semibold tracking-[-0.02em]">
            The station network is not answering
          </h1>
          <p className="mt-2 text-[0.86rem] leading-relaxed text-soft">{error}</p>
          <button
            type="button"
            onClick={refresh}
            className="mt-4 rounded-full bg-ink px-4 py-2 font-mono text-[10px] tracking-[0.12em] text-white uppercase transition-opacity hover:opacity-90"
          >
            Try again
          </button>
        </div>
      </div>
    )
  }

  if (status === 'loading' || loading) {
    return (
      <div className="px-4 pt-[max(1.75rem,env(safe-area-inset-top))] pb-6 lg:px-8 lg:pt-9">
        <div className="mx-auto max-w-[26rem] rounded-[1.4rem] border border-white/70 bg-white/70 p-6 backdrop-blur">
          <p className="font-mono text-[10px] tracking-[0.16em] text-soft uppercase">Connecting</p>
          <p className="mt-1.5 font-display text-[1.3rem] font-semibold tracking-[-0.02em]">
            Reading the station network…
          </p>
          <div className="mt-4 h-1.5 w-full overflow-hidden rounded-full bg-ink/8">
            <motion.div
              className="h-full w-1/3 rounded-full bg-ink/30"
              animate={{ x: ['-100%', '300%'] }}
              transition={{ duration: 1.4, repeat: Infinity, ease: 'linear' }}
            />
          </div>
        </div>
      </div>
    )
  }

  return <>{children}</>
}

export default function App() {
  const location = useLocation()
  const reduce = useReducedMotion()
  const [sheetOpen, setSheetOpen] = useState(false)

  const base = basePath(location.pathname)
  const screen = screenOf(location.pathname)

  // Freeze the slide direction for the screen that is entering, so the outgoing
  // one keeps the direction it was rendered with.
  const [nav, setNav] = useState({ base, direction: 1 })
  if (nav.base !== base) {
    setNav({ base, direction: directionBetween(screenOf(nav.base), screen) })
  }

  useEffect(() => {
    window.scrollTo({ top: 0, behavior: 'auto' })
  }, [base])

  const motionProps = pageMotion(nav.direction, reduce)

  return (
    <NetworkProvider>
    <div className="relative min-h-dvh overflow-x-clip">
      <div className="pointer-events-none fixed inset-0 -z-10" aria-hidden>
        <div className="absolute inset-0 bg-[linear-gradient(180deg,#e8f1f5_0%,#f2f8fa_52%,#fbfdfd_100%)]" />
        <div className="animate-drift absolute -top-32 left-[-18%] h-[26rem] w-[34rem] rounded-full bg-[radial-gradient(circle,rgba(107,167,193,0.26),transparent_66%)] blur-2xl" />
        <div className="absolute -top-10 right-[-16%] h-[20rem] w-[24rem] rounded-full bg-[radial-gradient(circle,rgba(255,206,138,0.22),transparent_68%)] blur-2xl" />
      </div>

      <SideNav />

      <main className="relative w-full pb-36 lg:pb-12 lg:pl-[5.5rem]">
        <div className="mx-auto w-full max-w-[30rem] lg:max-w-[70rem]">
          <AnimatePresence mode="wait" initial={false}>
            <motion.div key={nav.base} {...motionProps}>
              <Gate>
              <Routes location={location}>
                <Route index element={<NowScreen onMenu={() => setSheetOpen(true)} />} />
                <Route
                  path="history/:range?"
                  element={<HistoryScreen onMenu={() => setSheetOpen(true)} />}
                />
                <Route path=":metric/:range?" element={<MetricScreen />} />
                <Route path="*" element={<Navigate to="/" replace />} />
              </Routes>
              </Gate>
            </motion.div>
          </AnimatePresence>
        </div>
      </main>

      <TabBar />
      <NetworkSheet open={sheetOpen} onClose={() => setSheetOpen(false)} />
    </div>
    </NetworkProvider>
  )
}
