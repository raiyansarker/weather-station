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
  ListAlertsParams,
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
  /** Round trip measured by the API when it wrote the command. */
  rttMs: number | null
}

export const COMMAND_ACK_TIMEOUT_MS = 10_000

export async function awaitCommandAck(
  deviceId: string,
  commandId: string,
  timeoutMs = COMMAND_ACK_TIMEOUT_MS,
  intervalMs = 200,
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
      const fields = hit.fields ?? {}
      return {
        ok: fields.ok === true,
        error: typeof fields.error === 'string' ? fields.error : '',
        payload: (fields.payload as Record<string, unknown> | null) ?? null,
        rttMs: typeof fields.command_rtt_ms === 'number' ? fields.command_rtt_ms : null,
      }
    }
  }
  return null
}

/** One line for the command toast: what ran, how many ms it took, where. */
export function formatCommandResult(
  name: string,
  deviceLabel: string,
  ack: CommandAck | null,
): string {
  const command = name.toUpperCase()
  const target = deviceLabel ? ` · ${deviceLabel}` : ''
  if (!ack) return `${command} no ack after ${COMMAND_ACK_TIMEOUT_MS / 1000} s${target}`
  if (!ack.ok) return `${command} failed · ${ack.error || 'device error'}${target}`
  if (ack.rttMs == null) return `${command} acked${target}`
  return `${command} ${ack.rttMs} ms${target}`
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

export function listAlerts({
  acknowledged,
  severity,
  limit = 50,
  offset = 0,
}: ListAlertsParams = {}) {
  const q = new URLSearchParams({ limit: String(limit) })
  if (acknowledged != null) q.set('acknowledged', String(acknowledged))
  if (severity) q.set('severity', severity)
  if (offset > 0) q.set('offset', String(offset))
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
