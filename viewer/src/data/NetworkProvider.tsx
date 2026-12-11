import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'

import { ApiError, getRange, getSnapshot, type RangeData, type RangeKey, type Snapshot } from './api'
import { NetworkContext, type NetworkValue, type Status } from './network'

/**
 * The network feed.
 *
 * Everything the UI shows comes from two public endpoints: `/current` for the
 * live snapshot and one `/readings` call per range. The three range payloads are
 * a few KB each, so they are fetched together at start-up: switching 24 h / 7 d /
 * 30 d then costs nothing and never flashes a spinner. `/current` is polled, and
 * the series are refetched when a newer reading moves the buckets.
 */

const RANGE_KEYS: RangeKey[] = ['day', 'week', 'month']

export function NetworkProvider({ children }: { children: ReactNode }) {
  const [snapshot, setSnapshot] = useState<Snapshot | null>(null)
  const [ranges, setRanges] = useState<Partial<Record<RangeKey, RangeData>>>({})
  const [status, setStatus] = useState<Status>('loading')
  const [error, setError] = useState<string | null>(null)
  const [stalled, setStalled] = useState(false)
  const [loading, setLoading] = useState(true)

  // Newest reading each range payload was built from, so a fresh reading can
  // invalidate the series without refetching them on every poll.
  const builtAt = useRef<Partial<Record<RangeKey, number>>>({})
  const inFlight = useRef<AbortController | null>(null)

  const load = useCallback(async (options: { silent?: boolean; initial?: boolean } = {}) => {
    inFlight.current?.abort()
    const controller = new AbortController()
    inFlight.current = controller
    // The first read is already covered by the initial `loading` state, so it
    // does not need to set it synchronously from inside the effect.
    if (!options.silent && !options.initial) setLoading(true)

    try {
      const [nextSnapshot, ...series] = await Promise.all([
        getSnapshot(controller.signal),
        ...RANGE_KEYS.map((key) => getRange(key, controller.signal)),
      ])

      const nextRanges: Partial<Record<RangeKey, RangeData>> = {}
      RANGE_KEYS.forEach((key, index) => {
        nextRanges[key] = series[index]
        builtAt.current[key] = nextSnapshot.recordedAt ?? 0
      })

      setSnapshot(nextSnapshot)
      setRanges(nextRanges)
      setStatus('ready')
      setError(null)
      setStalled(false)
    } catch (cause) {
      if (cause instanceof DOMException && cause.name === 'AbortError') return
      const message =
        cause instanceof ApiError ? cause.message : 'The network could not be reached.'
      setStatus((current) => (current === 'ready' ? 'ready' : 'error'))
      setError(message)
      setStalled(true)
    } finally {
      if (!controller.signal.aborted) setLoading(false)
    }
  }, [])

  useEffect(() => {
    // Fetching an external system on mount is the one legitimately synchronous
    // call here: the first paint is already covered by the initial state.
    // oxlint-disable-next-line react-hooks/set-state-in-effect
    void load({ initial: true })
    const timer = setInterval(() => void load({ silent: true }), 60_000)
    return () => {
      clearInterval(timer)
      inFlight.current?.abort()
    }
  }, [load])

  // A reading newer than the series that is on screen means the buckets moved.
  useEffect(() => {
    if (!snapshot) return
    const stale = RANGE_KEYS.some((key) => builtAt.current[key] !== (snapshot.recordedAt ?? 0))
    if (!stale) return
    let cancelled = false
    Promise.all(RANGE_KEYS.map((key) => getRange(key)))
      .then((series) => {
        if (cancelled) return
        const next: Partial<Record<RangeKey, RangeData>> = {}
        RANGE_KEYS.forEach((key, index) => {
          next[key] = series[index]
          builtAt.current[key] = snapshot.recordedAt ?? 0
        })
        setRanges(next)
      })
      .catch(() => {
        /* keep the series already on screen */
      })
    return () => {
      cancelled = true
    }
  }, [snapshot])

  const value = useMemo<NetworkValue>(
    () => ({
      status,
      snapshot,
      ranges,
      error,
      stalled,
      refresh: () => void load(),
      loading,
    }),
    [status, snapshot, ranges, error, stalled, loading, load],
  )

  return <NetworkContext.Provider value={value}>{children}</NetworkContext.Provider>
}

