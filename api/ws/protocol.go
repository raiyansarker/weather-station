package ws

import (
	"encoding/json"
	"time"
)

const (
	TypeChallenge     = "challenge"
	TypeAuth          = "auth"
	TypeTelemetry     = "telemetry"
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

type CommandFrame struct {
	Type    string          `json:"type"`
	ID      string          `json:"id"`
	Name    string          `json:"name"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

type CommandResultFrame struct {
	Type  string `json:"type"`
	ID    string `json:"id"`
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

type ErrorFrame struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

type PingPongFrame struct {
	Type string `json:"type"`
}

// AllowedCommands are the v1 command names the admin API may send.
var AllowedCommands = map[string]bool{
	"ping":                   true,
	"reboot":                 true,
	"set_telemetry_interval": true,
}
