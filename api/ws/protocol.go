package ws

import (
	"encoding/json"
	"time"
)

const (
	TypeChallenge     = "challenge"
	TypeAuth          = "auth"
	TypeTelemetry     = "telemetry"
	TypeLog           = "log"
	TypeStatus        = "status"
	TypeCommand       = "command"
	TypeCommandResult = "command_result"
	TypeError         = "error"
	TypePing          = "ping"
	TypePong          = "pong"
)

type Envelope struct {
	Type string `json:"type"`
}

type ChallengeFrame struct {
	Type      string    `json:"type"`
	Nonce     string    `json:"nonce"`
	ExpiresAt time.Time `json:"expires_at"`
}

type AuthFrame struct {
	Type      string `json:"type"`
	DeviceID  string `json:"device_id"`
	Signature string `json:"signature"`
}

type TelemetryFrame struct {
	Type                string    `json:"type"`
	RecordedAt          time.Time `json:"recorded_at"`
	TemperatureC        float64   `json:"temperature_c"`
	RelativeHumidityPct float64   `json:"relative_humidity_pct"`
	PressureHpa         float64   `json:"pressure_hpa"`
	LightLevel          int       `json:"light_level"`
}

// LogFrame is a device-emitted log line stored for the admin Logs view.
type LogFrame struct {
	Type       string          `json:"type"`
	RecordedAt time.Time       `json:"recorded_at,omitempty"`
	Level      string          `json:"level"`
	Source     string          `json:"source,omitempty"`
	Message    string          `json:"message"`
	Fields     json.RawMessage `json:"fields,omitempty"`
}

// StatusFrame is a live device snapshot. Server upserts onto the devices row
// (not appended as history).
type StatusFrame struct {
	Type        string `json:"type"`
	WifiRssiDbm *int   `json:"wifi_rssi_dbm,omitempty"`
	FreeHeapKb  *int   `json:"free_heap_kb,omitempty"`
	UptimeSec   *int   `json:"uptime_sec,omitempty"`
	Firmware    string `json:"firmware,omitempty"`
	IP          string `json:"ip,omitempty"`
	SSID        string `json:"ssid,omitempty"`
}

type CommandFrame struct {
	Type    string          `json:"type"`
	ID      string          `json:"id"`
	Name    string          `json:"name"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

type CommandResultFrame struct {
	Type    string          `json:"type"`
	ID      string          `json:"id"`
	OK      bool            `json:"ok"`
	Error   string          `json:"error,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

type ErrorFrame struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

// PingPongFrame is an application-level RTT probe (not ICMP).
type PingPongFrame struct {
	Type  string `json:"type"`
	ID    string `json:"id,omitempty"`
	TS    int64  `json:"ts,omitempty"`     // unix milliseconds when server sent the ping
	RttMs int64  `json:"rtt_ms,omitempty"` // last server-measured RTT, echoed on ping
}

// AllowedCommands are the v1 command names the admin API may send.
var AllowedCommands = map[string]bool{
	"ping":                   true,
	"reboot":                 true,
	"set_telemetry_interval": true,
}
