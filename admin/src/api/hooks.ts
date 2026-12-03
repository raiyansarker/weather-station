import {
  useMutation,
  useQuery,
  useQueryClient,
  type UseQueryOptions,
} from '@tanstack/react-query'

import { ApiError } from './client'
import {
  ackAlert,
  createDevice,
  listAlerts,
  deleteDevice,
  getDevice,
  getLiveWeather,
  getWeatherHistory,
  getWifiHistory,
  listBeacons,
  listDevices,
  listLogs,
  listPings,
  sendDeviceCommand,
} from './devices'
import type {
  ApiWeatherReading,
  CreateDeviceBody,
  ListAlertsParams,
  ListLogsParams,
  SendCommandBody,
} from './types'

/** Live fleet state — online status, last seen. */
export const REFRESH_DEVICES_MS = 5_000
/** Live reading for open device detail. */
export const REFRESH_LIVE_MS = 5_000
/** Device log tail. */
export const REFRESH_LOGS_MS = 10_000
/** History ranges are heavier; refresh slowly. */
export const REFRESH_HISTORY_MS = 60_000

export const deviceKeys = {
  all: ['devices'] as const,
  list: () => [...deviceKeys.all, 'list'] as const,
  detail: (id: string) => [...deviceKeys.all, 'detail', id] as const,
  live: (id: string) => [...deviceKeys.all, 'live', id] as const,
  history: (id: string, from: string, to: string) =>
    [...deviceKeys.all, 'history', id, from, to] as const,
  wifiHistory: (id: string, from: string, to: string) =>
    [...deviceKeys.all, 'wifi-history', id, from, to] as const,
}

export const logKeys = {
  all: ['logs'] as const,
  list: (params: ListLogsParams) => [...logKeys.all, 'list', params] as const,
}

export function useDevicesQuery(
  options?: Omit<UseQueryOptions<Awaited<ReturnType<typeof listDevices>>>, 'queryKey' | 'queryFn'>,
) {
  return useQuery({
    queryKey: deviceKeys.list(),
    queryFn: listDevices,
    refetchInterval: REFRESH_DEVICES_MS,
    ...options,
  })
}

export function useDeviceQuery(
  id: string,
  options?: Omit<UseQueryOptions<Awaited<ReturnType<typeof getDevice>>>, 'queryKey' | 'queryFn'>,
) {
  return useQuery({
    queryKey: deviceKeys.detail(id),
    queryFn: () => getDevice(id),
    enabled: Boolean(id),
    refetchInterval: REFRESH_DEVICES_MS,
    ...options,
  })
}

export function useLiveWeatherQuery(deviceId: string, enabled = true) {
  return useQuery({
    queryKey: deviceKeys.live(deviceId),
    queryFn: async (): Promise<ApiWeatherReading | null> => {
      try {
        return await getLiveWeather(deviceId)
      } catch (err) {
        // No readings yet is empty state, not a hard failure.
        if (err instanceof ApiError && err.status === 404) return null
        throw err
      }
    },
    enabled: Boolean(deviceId) && enabled,
    refetchInterval: REFRESH_LIVE_MS,
    retry: 1,
  })
}

export function useWeatherHistoryQuery(deviceId: string, from: string, to: string, enabled = true) {
  return useQuery({
    queryKey: deviceKeys.history(deviceId, from, to),
    queryFn: () => getWeatherHistory(deviceId, from, to),
    enabled: Boolean(deviceId && from && to) && enabled,
    refetchInterval: REFRESH_HISTORY_MS,
    staleTime: REFRESH_HISTORY_MS,
  })
}

export function useWifiHistoryQuery(deviceId: string, from: string, to: string, enabled = true) {
  return useQuery({
    queryKey: deviceKeys.wifiHistory(deviceId, from, to),
    queryFn: () => getWifiHistory(deviceId, from, to),
    enabled: Boolean(deviceId && from && to) && enabled,
    refetchInterval: REFRESH_HISTORY_MS,
    staleTime: REFRESH_HISTORY_MS,
  })
}

export function useLogsQuery(params: ListLogsParams, enabled = true) {
  return useQuery({
    queryKey: logKeys.list(params),
    queryFn: () => listLogs(params),
    enabled,
    refetchInterval: REFRESH_LOGS_MS,
  })
}

export function useCreateDeviceMutation() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: CreateDeviceBody) => createDevice(body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: deviceKeys.all })
    },
  })
}

export function useDeleteDeviceMutation() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => deleteDevice(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: deviceKeys.all })
      void qc.invalidateQueries({ queryKey: logKeys.all })
    },
  })
}

export function useSendCommandMutation() {
  return useMutation({
    mutationFn: ({ deviceId, body }: { deviceId: string; body: SendCommandBody }) =>
      sendDeviceCommand(deviceId, body),
  })
}

export const alertKeys = {
  all: ['alerts'] as const,
  list: (params: ListAlertsParams) => [...alertKeys.all, 'list', params] as const,
}

/** Dashboard card: only open alerts, capped. */
export function useAlertsQuery(acknowledged?: boolean, limit = 50) {
  return useQuery({
    queryKey: alertKeys.list({ acknowledged, limit }),
    queryFn: () => listAlerts({ acknowledged, limit }),
    refetchInterval: REFRESH_LOGS_MS,
  })
}

/** Alerts page: every filter is part of the cache key, so paging refetches. */
export function useAlertsPageQuery(params: ListAlertsParams) {
  return useQuery({
    queryKey: alertKeys.list(params),
    queryFn: () => listAlerts(params),
    refetchInterval: REFRESH_LOGS_MS,
    placeholderData: (previous) => previous,
  })
}

export function useAckAlertMutation() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => ackAlert(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: alertKeys.all })
    },
  })
}

export const beaconKeys = {
  all: ['beacons'] as const,
  recent: (limit: number) => [...beaconKeys.all, 'recent', limit] as const,
}

export function useBeaconsQuery(limit = 30) {
  return useQuery({
    queryKey: beaconKeys.recent(limit),
    queryFn: () => listBeacons(limit),
    refetchInterval: REFRESH_DEVICES_MS,
  })
}

export const pingKeys = {
  all: ['pings'] as const,
  recent: (from: string) => [...pingKeys.all, 'recent', from] as const,
}

export function usePingsQuery(from: string, enabled = true) {
  return useQuery({
    queryKey: pingKeys.recent(from),
    queryFn: () => listPings(from),
    enabled,
    refetchInterval: REFRESH_LIVE_MS,
    staleTime: REFRESH_LIVE_MS,
  })
}
