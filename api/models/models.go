package models

import (
	"encoding/json"
	"time"
)

// WeatherReading represents a single weather data point returned by the API.
type WeatherReading struct {
	ID                  string    `json:"id" example:"123e4567-e89b-12d3-a456-426614174000"`
	DeviceID            string    `json:"device_id" example:"01HZXK8R9M2N3P4Q5R6S7T8U9V"`
	RecordedAt          time.Time `json:"recorded_at" example:"2026-10-10T10:00:00Z"`
	TemperatureC        float64   `json:"temperature_c" example:"25.5"`
	RelativeHumidityPct float64   `json:"relative_humidity_pct" example:"60.0"`
	PressureHpa         float64   `json:"pressure_hpa" example:"1012.5"`
	LightLevel          int       `json:"light_level" example:"3500"`
}

// Device is the admin-facing device record.
type Device struct {
	ID            string     `json:"id" example:"01HZXK8R9M2N3P4Q5R6S7T8U9V"`
	DeviceID      string     `json:"device_id" example:"esp32-station-01"`
	Name          string     `json:"name" example:"Roof station"`
	PublicKeySpki string     `json:"public_key_spki"`
	Location      string     `json:"location" example:"roof"`
	Status        string     `json:"status" example:"active"`
	Online        bool       `json:"online"`
	CreatedAt     time.Time  `json:"created_at"`
	LastSeenAt    *time.Time `json:"last_seen_at,omitempty"`
	// Live snapshot (upserted on the devices row; not historical).
	WifiRssiDbm *int       `json:"wifi_rssi_dbm,omitempty"`
	RttMs       *int       `json:"rtt_ms,omitempty"`
	FreeHeapKb  *int       `json:"free_heap_kb,omitempty"`
	UptimeSec   *int       `json:"uptime_sec,omitempty"`
	Firmware    *string    `json:"firmware,omitempty"`
	IP          *string    `json:"ip,omitempty"`
	SSID        *string    `json:"ssid,omitempty"`
	StatusAt    *time.Time `json:"status_at,omitempty"`
}

// CreateDeviceRequest registers a new device. The primary key (ULID) is assigned by the server.
type CreateDeviceRequest struct {
	DeviceID      string `json:"device_id" example:"esp32-station-01"`
	Name          string `json:"name" example:"Roof station"`
	Location      string `json:"location" example:"roof"`
	PublicKeySpki string `json:"public_key_spki"`
}

// SendCommandRequest enqueues a command over the device WebSocket.
type SendCommandRequest struct {
	Name    string          `json:"name" example:"ping"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

// WifiReading is a historical Wi‑Fi RSSI sample.
type WifiReading struct {
	ID         string    `json:"id"`
	DeviceID   string    `json:"device_id"`
	RecordedAt time.Time `json:"recorded_at"`
	RssiDbm    int       `json:"rssi_dbm"`
	SSID       string    `json:"ssid"`
}

// DeviceLog is a device-emitted log row for the admin Logs view.
type DeviceLog struct {
	ID         string          `json:"id"`
	DeviceID   string          `json:"device_id"`
	RecordedAt time.Time       `json:"recorded_at"`
	Level      string          `json:"level"`
	Source     string          `json:"source"`
	Message    string          `json:"message"`
	Fields     json.RawMessage `json:"fields"`
}

// DeviceLogList is a paginated log response.
type DeviceLogList struct {
	Items []DeviceLog `json:"items"`
	Total int64       `json:"total"`
}

// ErrorResponse represents a standard error response.
type ErrorResponse struct {
	Error string `json:"error" example:"Invalid request"`
	Code  int    `json:"code" example:"400"`
}

// FleetAlert is a dashboard alert event; admins acknowledge via the API.
type FleetAlert struct {
	ID           string     `json:"id"`
	CreatedAt    time.Time  `json:"created_at"`
	DeviceID     string     `json:"device_id"`
	Severity     string     `json:"severity" example:"warning"`
	Title        string     `json:"title"`
	Detail       string     `json:"detail"`
	Acknowledged bool       `json:"acknowledged"`
}

// FleetAlertList bundles alerts with the current open count.
type FleetAlertList struct {
	Items     []FleetAlert `json:"items"`
	OpenCount int64        `json:"open_count"`
}

// DeviceBeacon is a historical device status snapshot.
type DeviceBeacon struct {
	ID          string     `json:"id"`
	DeviceID    string     `json:"device_id"`
	RecordedAt  time.Time  `json:"recorded_at"`
	WifiRssiDbm *int       `json:"wifi_rssi_dbm,omitempty"`
	FreeHeapKb  *int       `json:"free_heap_kb,omitempty"`
	UptimeSec   *int       `json:"uptime_sec,omitempty"`
	Firmware    *string    `json:"firmware,omitempty"`
	IP          *string    `json:"ip,omitempty"`
	SSID        *string    `json:"ssid,omitempty"`
}

// DevicePing is one application-level RTT probe sample.
type DevicePing struct {
	ID         string    `json:"id"`
	DeviceID   string    `json:"device_id"`
	RecordedAt time.Time `json:"recorded_at"`
	LatencyMs  int       `json:"latency_ms"`
}
