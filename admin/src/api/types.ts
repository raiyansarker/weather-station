export type ApiDevice = {
  id: string
  name: string
  public_key_spki: string
  location: string
  status: string
  online: boolean
  created_at: string
  last_seen_at?: string | null
}

export type ApiWeatherReading = {
  id: string
  device_id: string
  recorded_at: string
  temperature_c: number
  relative_humidity_pct: number
  pressure_hpa: number
  light_level: number
}

export type CreateDeviceBody = {
  id: string
  name: string
  location?: string
  public_key_spki: string
}

export type SendCommandBody = {
  name: 'ping' | 'reboot' | 'set_telemetry_interval'
  payload?: unknown
}

export type ApiErrorBody = {
  error?: string
  code?: number
}
