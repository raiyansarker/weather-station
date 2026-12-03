export type ApiDevice = {
  id: string
  device_id: string
  name: string
  public_key_spki: string
  location: string
  status: string
  online: boolean
  created_at: string
  last_seen_at?: string | null
  /** Live snapshot fields — upserted on the devices row, not historical. */
  wifi_rssi_dbm?: number | null
  rtt_ms?: number | null
  free_heap_kb?: number | null
  uptime_sec?: number | null
  firmware?: string | null
  ip?: string | null
  ssid?: string | null
  status_at?: string | null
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

export type ApiWifiReading = {
  id: string
  device_id: string
  recorded_at: string
  rssi_dbm: number
  ssid: string
}

export type CreateDeviceBody = {
  device_id: string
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

export type ApiLogLevel = 'debug' | 'info' | 'warn' | 'error'

export type ApiDeviceLog = {
  id: string
  device_id: string
  recorded_at: string
  level: ApiLogLevel | string
  source: string
  message: string
  fields: Record<string, unknown> | null
}

export type ListLogsParams = {
  device_id?: string
  level?: string
  source?: string
  q?: string
  limit?: number
  offset?: number
}

export type ApiDeviceLogList = {
  items: ApiDeviceLog[]
  total: number
}

export type ApiFleetAlert = {
  id: string
  created_at: string
  device_id: string
  severity: 'info' | 'warning' | 'critical' | string
  title: string
  detail: string
  acknowledged: boolean
}

export type ApiFleetAlertList = {
  items: ApiFleetAlert[]
  open_count: number
  /** Rows matching the filters, for pagination. */
  total: number
}

export type ListAlertsParams = {
  acknowledged?: boolean
  severity?: string
  limit?: number
  offset?: number
}

export type ApiDeviceBeacon = {
  id: string
  device_id: string
  recorded_at: string
  wifi_rssi_dbm?: number | null
  free_heap_kb?: number | null
  uptime_sec?: number | null
  firmware?: string | null
  ip?: string | null
  ssid?: string | null
}

export type ApiDevicePing = {
  id: string
  device_id: string
  recorded_at: string
  latency_ms: number
}
