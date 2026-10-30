import { apiFetch } from './client'
import type {
  ApiDevice,
  ApiWeatherReading,
  CreateDeviceBody,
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

export function sendDeviceCommand(deviceId: string, body: SendCommandBody) {
  return apiFetch<{ message: string; command_id: string; name: string }>(
    `/api/v1/admin/devices/${encodeURIComponent(deviceId)}/commands`,
    {
      method: 'POST',
      body: JSON.stringify(body),
    },
  )
}
