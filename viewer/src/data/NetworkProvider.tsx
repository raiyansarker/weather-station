import { useMemo, type ReactNode } from 'react'
import { useQueries, useQuery, useQueryClient } from '@tanstack/react-query'

import { ApiError, getRange, getSnapshot, type RangeData, type RangeKey, type Snapshot } from './api'
import { NetworkContext, type NetworkValue, type Status } from './network'

/**
 * The network feed, on TanStack Query.
 *
 * Everything the UI shows comes from two public endpoints: `/current` for the
 * live snapshot and one `/readings` call per range. Query owns the timers,
 * the retries and the cancellation; this file only maps query state onto the
 * `NetworkValue` the screens already read.
 *
 * Two intervals, on purpose:
 *
 * - `/current` every POLL_MS (10 s), because a station posts every few seconds
 *   and the live reading on screen should follow it;
 * - the series every SERIES_MS (60 s), because hourly and daily buckets cannot
 *   move faster than that. Polling three ranges on the fast clock would be five
 *   calls a minute where one is enough, and the public endpoints no longer cache,
 *   so that would be paid in database queries.
 *
 * The query client is configured in `main.tsx` with `retry: false`: the next
 * poll is the retry.
 */

const RANGE_KEYS: RangeKey[] = ['day', 'week', 'month']

const POLL_MS = 10_000
const SERIES_MS = 60_000

/** Query keys. One prefix for the whole feed, so a refresh invalidates it all. */
const feedKey = ['public'] as const
const snapshotKey = [...feedKey, 'current'] as const
const rangeKey = (range: RangeKey) => [...feedKey, 'readings', range] as const

function failureMessage(cause: unknown): string {
  return cause instanceof ApiError ? cause.message : 'The network could not be reached.'
}

export function NetworkProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient()

  const snapshotQuery = useQuery({
    queryKey: snapshotKey,
    queryFn: ({ signal }) => getSnapshot(signal),
    refetchInterval: POLL_MS,
    // A phone that comes back to the tab should show current conditions rather
    // than wait for the next tick.
    refetchIntervalInBackground: true,
  })

  // Each range is its own query, so a slow or failing one cannot hold the
  // others (or the live reading) back.
  const rangeQueries = useQueries({
    queries: RANGE_KEYS.map((range) => ({
      queryKey: rangeKey(range),
      queryFn: ({ signal }: { signal: AbortSignal }) => getRange(range, signal),
      refetchInterval: SERIES_MS,
      refetchIntervalInBackground: true,
    })),
  })

  const [dayData, weekData, monthData] = rangeQueries.map((query) => query.data)

  const ranges = useMemo<Partial<Record<RangeKey, RangeData>>>(() => {
    const next: Partial<Record<RangeKey, RangeData>> = {}
    if (dayData) next.day = dayData
    if (weekData) next.week = weekData
    if (monthData) next.month = monthData
    return next
  }, [dayData, weekData, monthData])

  const snapshot: Snapshot | null = snapshotQuery.data ?? null
  const failed = snapshotQuery.isError

  // 'ready' wins over a failed poll: data on screen is still the last reading the
  // station sent, and the screens show that as `stalled` rather than offline.
  const status: Status = snapshot ? 'ready' : failed ? 'error' : 'loading'

  const value = useMemo<NetworkValue>(
    () => ({
      status,
      snapshot,
      ranges,
      error: failed ? failureMessage(snapshotQuery.error) : null,
      stalled: failed && snapshot !== null,
      // The first payload has not arrived yet; a background poll never blanks
      // the screen.
      loading: snapshotQuery.isFetching && snapshot === null,
      refresh: () => {
        void queryClient.invalidateQueries({ queryKey: feedKey })
      },
    }),
    [status, snapshot, ranges, failed, snapshotQuery.error, snapshotQuery.isFetching, queryClient],
  )

  return <NetworkContext.Provider value={value}>{children}</NetworkContext.Provider>
}
