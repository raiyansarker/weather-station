import { apiFetch } from './client'
import type {
  ApiDevice,
  ApiDeviceBeacon,
  ApiDeviceLogList,
  ApiDevicePing,
  ApiFleetAlertList,
  ApiWeatherReading,
  ApiWifiReading,
  CreateDeviceBody,
  ListLogsParams,
  SendCommandBody,
} from './types'

export function listDevices() {
  return apiFetch<ApiDevice[]>('/api/v1/admin/devices')
}

export function getDevice(id: string) {
  return apiFetch<ApiDevice>(`/api/v1/admin/devices/${encodeURIComponent(id)}`)
}

export function createDevice(body: CreateDeviceBody) {
  return apiFetch<ApiDevice>('/api/v1/admin/devices', {
    method: 'POST',
    body: JSON.stringify(body),
  })
}

export function deleteDevice(id: string) {
  return apiFetch<void>(`/api/v1/admin/devices/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  })
}

export function getLiveWeather(deviceId: string) {
  return apiFetch<ApiWeatherReading>(
    `/api/v1/admin/devices/${encodeURIComponent(deviceId)}/weather/live`,
  )
}

export function getWeatherHistory(deviceId: string, from: string, to: string) {
  const params = new URLSearchParams({ from, to })
  return apiFetch<ApiWeatherReading[]>(
    `/api/v1/admin/devices/${encodeURIComponent(deviceId)}/weather/history?${params}`,
  )
}

export function getWifiHistory(deviceId: string, from: string, to: string) {
  const params = new URLSearchParams({ from, to })
  return apiFetch<ApiWifiReading[]>(
    `/api/v1/admin/devices/${encodeURIComponent(deviceId)}/wifi/history?${params}`,
  )
}

export function sendDeviceCommand(deviceId: string, body: SendCommandBody) {
  return apiFetch<{ message: string; command_id: string; name: string }>(
    `/api/v1/admin/devices/${encodeURIComponent(deviceId)}/commands`,
    {
      method: 'POST',
      body: JSON.stringify(body),
    },
  )
}

export type CommandAck = {
  ok: boolean
  error: string
  payload: Record<string, unknown> | null
}

export async function awaitCommandAck(
  deviceId: string,
  commandId: string,
  timeoutMs = 10_000,
  intervalMs = 700,
): Promise<CommandAck | null> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    await new Promise((resolve) => setTimeout(resolve, intervalMs))
    let res
    try {
      res = await listLogs({ device_id: deviceId, q: commandId, limit: 5 })
    } catch {
      continue
    }
    const hit = res.items.find(
      (item) => (item.fields?.command_id as string | undefined) === commandId,
    )
    if (hit) {
      return {
        ok: hit.fields?.ok === true,
        error: typeof hit.fields?.error === 'string' ? hit.fields.error : '',
        payload: (hit.fields?.payload as Record<string, unknown> | null) ?? null,
      }
    }
  }
  return null
}

export function listLogs(params: ListLogsParams = {}) {
  const q = new URLSearchParams()
  if (params.device_id) q.set('device_id', params.device_id)
  if (params.level) q.set('level', params.level)
  if (params.source) q.set('source', params.source)
  if (params.q) q.set('q', params.q)
  if (params.limit != null) q.set('limit', String(params.limit))
  if (params.offset != null) q.set('offset', String(params.offset))
  const qs = q.toString()
  return apiFetch<ApiDeviceLogList>(`/api/v1/admin/logs${qs ? `?${qs}` : ''}`)
}

export function listAlerts(acknowledged?: boolean, limit = 50) {
  const q = new URLSearchParams({ limit: String(limit) })
  if (acknowledged != null) q.set('acknowledged', String(acknowledged))
  return apiFetch<ApiFleetAlertList>(`/api/v1/admin/alerts?${q}`)
}

export function ackAlert(id: string) {
  return apiFetch<void>(`/api/v1/admin/alerts/${encodeURIComponent(id)}/ack`, {
    method: 'POST',
  })
}

export function listBeacons(limit = 30) {
  return apiFetch<ApiDeviceBeacon[]>(`/api/v1/admin/beacons?limit=${limit}`)
}

export function listPings(from?: string, limit = 500) {
  const q = new URLSearchParams({ limit: String(limit) })
  if (from) q.set('from', from)
  return apiFetch<ApiDevicePing[]>(`/api/v1/admin/pings?${q}`)
}
