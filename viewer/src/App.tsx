import { motion, useReducedMotion } from 'framer-motion'

import { DayArc } from './components/DayArc'
import { diu, formatClock, todayHours } from './data/demo'

export default function App() {
  const reduce = useReducedMotion()
  const nowHour = new Date(diu.updatedAt).getUTCHours()

  return (
    <div className="relative min-h-dvh overflow-x-clip">
      {/* Place atmosphere — one sky for DIU */}
      <div className="pointer-events-none absolute inset-0" aria-hidden>
        <div className="absolute inset-0 bg-[linear-gradient(165deg,#7fa9c0_0%,#c5d7df_45%,#e7eef0_100%)]" />
        <div className="animate-sky absolute inset-0 bg-[radial-gradient(circle_at_76%_14%,rgba(212,137,58,0.42),transparent_32%)]" />
        <div className="absolute inset-0 bg-[radial-gradient(120%_80%_at_50%_100%,rgba(231,238,240,0.92),transparent_55%)]" />
      </div>

      <div className="relative z-10 mx-auto flex min-h-dvh w-full max-w-2xl flex-col px-6 pt-8 pb-12 sm:px-8">
        <header className="animate-in">
          <p className="text-sm font-medium tracking-[0.08em] text-soft uppercase">
            Campus weather
          </p>
          <h1 className="font-serif mt-2 text-[clamp(3.5rem,14vw,5.5rem)] leading-[0.9] tracking-tight text-ink">
            {diu.place}
          </h1>
          <p className="mt-3 text-soft">{diu.campus}</p>
        </header>

        <main className="animate-in mt-14 flex flex-1 flex-col [animation-delay:80ms]">
          <motion.div
            initial={reduce ? false : { opacity: 0, y: 12 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.55, ease: [0.22, 1, 0.36, 1] }}
          >
            <p className="font-serif text-[clamp(5.5rem,22vw,8.5rem)] leading-none tracking-[-0.03em] text-ink">
              {Math.round(diu.temperatureC)}
              <span className="text-[0.35em] text-warm">°</span>
            </p>

            <div className="mt-5 flex flex-wrap items-baseline gap-x-4 gap-y-1">
              <p className="text-xl font-semibold text-ink">{diu.condition}</p>
              <p className="text-soft">
                H {diu.highC}° · L {diu.lowC}°
              </p>
            </div>

            <p className="mt-6 max-w-md text-lg leading-relaxed text-ink/85">
              {diu.note}
            </p>

            <p className="mt-4 text-sm text-soft">{formatClock(diu.updatedAt)}</p>
          </motion.div>

          <dl className="animate-in mt-12 grid grid-cols-2 gap-x-6 gap-y-6 border-t border-line pt-8 sm:grid-cols-4 [animation-delay:140ms]">
            {(
              [
                ['Feels like', `${diu.feelsLikeC.toFixed(1)}°`],
                ['Humidity', `${diu.humidityPct}%`],
                ['Pressure', `${diu.pressureHpa.toFixed(0)} hPa`],
                ['Light', `${diu.lightLevel}`],
              ] as const
            ).map(([label, value]) => (
              <div key={label}>
                <dt className="text-xs font-medium tracking-[0.06em] text-soft uppercase">
                  {label}
                </dt>
                <dd className="mt-1 text-lg font-semibold text-ink">{value}</dd>
              </div>
            ))}
          </dl>

          <p className="mt-3 text-sm text-soft sm:col-span-4">{diu.wind}</p>
        </main>

        <section className="animate-in mt-14 [animation-delay:180ms]">
          <h2 className="text-sm font-medium tracking-[0.06em] text-soft uppercase">
            Today on campus
          </h2>
          <div className="mt-4">
            <DayArc points={todayHours} nowHour={nowHour} />
          </div>
        </section>

        <footer className="animate-in mt-16 flex justify-between gap-4 text-xs tracking-[0.04em] text-soft uppercase [animation-delay:220ms]">
          <span>DIU · Ashulia</span>
          <span>Demo reading</span>
        </footer>
      </div>
    </div>
  )
}
