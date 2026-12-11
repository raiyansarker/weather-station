import { createContext, useContext } from 'react'

import type { RangeData, RangeKey, Snapshot } from './api'

/**
 * The network feed.
 *
 * Everything the UI shows comes from two public endpoints: `/current` for the
 * live snapshot and one `/readings` call per range. The three range payloads are
 * a few KB each, so they are fetched together at start-up: switching 24 h / 7 d /
 * 30 d then costs nothing and never flashes a spinner. `/current` is polled, and
 * a range is refetched when the snapshot's newest reading is newer than the one
 * that range was built from.
 */

export type Status = 'loading' | 'ready' | 'error'

export type NetworkValue = {
  status: Status
  snapshot: Snapshot | null
  ranges: Partial<Record<RangeKey, RangeData>>
  /** The first read failed: there is nothing to draw yet. */
  error: string | null
  /** A later poll failed while data is already on screen. */
  stalled: boolean
  refresh: () => void
  loading: boolean
}

const NetworkContext = createContext<NetworkValue | null>(null)

export { NetworkContext }

export function useNetwork(): NetworkValue {
  const value = useContext(NetworkContext)
  if (!value) throw new Error('useNetwork must be used inside NetworkProvider')
  return value
}
