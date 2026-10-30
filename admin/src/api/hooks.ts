import {
  useMutation,
  useQuery,
  useQueryClient,
  type UseQueryOptions,
} from '@tanstack/react-query'

import {
  createDevice,
  deleteDevice,
  getDevice,
  getLiveWeather,
  getWeatherHistory,
  listDevices,
  sendDeviceCommand,
} from './devices'
import type { CreateDeviceBody, SendCommandBody } from './types'

export const deviceKeys = {
  all: ['devices'] as const,
  list: () => [...deviceKeys.all, 'list'] as const,
  detail: (id: string) => [...deviceKeys.all, 'detail', id] as const,
  live: (id: string) => [...deviceKeys.all, 'live', id] as const,
  history: (id: string, from: string, to: string) =>
    [...deviceKeys.all, 'history', id, from, to] as const,
}

export function useDevicesQuery(
  options?: Omit<UseQueryOptions<Awaited<ReturnType<typeof listDevices>>>, 'queryKey' | 'queryFn'>,
) {
  return useQuery({
    queryKey: deviceKeys.list(),
    queryFn: listDevices,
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
    ...options,
  })
}

export function useLiveWeatherQuery(deviceId: string, enabled = true) {
  return useQuery({
    queryKey: deviceKeys.live(deviceId),
    queryFn: () => getLiveWeather(deviceId),
    enabled: Boolean(deviceId) && enabled,
    refetchInterval: 30_000,
  })
}

export function useWeatherHistoryQuery(deviceId: string, from: string, to: string, enabled = true) {
  return useQuery({
    queryKey: deviceKeys.history(deviceId, from, to),
    queryFn: () => getWeatherHistory(deviceId, from, to),
    enabled: Boolean(deviceId && from && to) && enabled,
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
    },
  })
}

export function useSendCommandMutation() {
  return useMutation({
    mutationFn: ({ deviceId, body }: { deviceId: string; body: SendCommandBody }) =>
      sendDeviceCommand(deviceId, body),
  })
}
