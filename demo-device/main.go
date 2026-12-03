package main

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"math/rand"
	"os"
	"os/signal"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"gopkg.in/yaml.v3"
)

const firmwareVersion = "1.4.2-demo"

// DeviceConfig matches the YAML flashed onto a real node (admin Add device export).
type DeviceConfig struct {
	Device struct {
		ID       string `yaml:"id"`
		Name     string `yaml:"name"`
		Location string `yaml:"location"`
	} `yaml:"device"`
	WiFi struct {
		SSID     string `yaml:"ssid"`
		Password string `yaml:"password"`
	} `yaml:"wifi"`
	API struct {
		BaseURL      string `yaml:"base_url"`
		WebsocketURL string `yaml:"websocket_url"`
		Auth         struct {
			Algorithm       string `yaml:"algorithm"`
			PrivateKeyPKCS8 string `yaml:"private_key_pkcs8"`
		} `yaml:"auth"`
	} `yaml:"api"`
	Telemetry struct {
		Sensors struct {
			Enabled     bool `yaml:"enabled"`
			IntervalSec int  `yaml:"interval_sec"`
		} `yaml:"sensors"`
		Internal struct {
			Enabled     bool `yaml:"enabled"`
			IntervalSec int  `yaml:"interval_sec"`
		} `yaml:"internal"`
	} `yaml:"telemetry"`
}

type challengeFrame struct {
	Type  string `json:"type"`
	Nonce string `json:"nonce"`
}

type authFrame struct {
	Type      string `json:"type"`
	DeviceID  string `json:"device_id"`
	Signature string `json:"signature"`
}

type telemetryFrame struct {
	Type                string    `json:"type"`
	RecordedAt          time.Time `json:"recorded_at"`
	TemperatureC        float64   `json:"temperature_c"`
	RelativeHumidityPct float64   `json:"relative_humidity_pct"`
	PressureHpa         float64   `json:"pressure_hpa"`
	LightLevel          int       `json:"light_level"`
}

type envelope struct {
	Type string `json:"type"`
}

type commandFrame struct {
	Type    string          `json:"type"`
	ID      string          `json:"id"`
	Name    string          `json:"name"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

type commandResultFrame struct {
	Type    string         `json:"type"`
	ID      string         `json:"id"`
	OK      bool           `json:"ok"`
	Error   string         `json:"error,omitempty"`
	Payload map[string]any `json:"payload,omitempty"`
}

type pingPongFrame struct {
	Type string `json:"type"`
	ID   string `json:"id,omitempty"`
	TS   int64  `json:"ts,omitempty"`
}

type logFrame struct {
	Type       string         `json:"type"`
	RecordedAt time.Time      `json:"recorded_at"`
	Level      string         `json:"level"`
	Source     string         `json:"source"`
	Message    string         `json:"message"`
	Fields     map[string]any `json:"fields,omitempty"`
}

// statusFrame upserts live snapshot fields on the server devices row.
type statusFrame struct {
	Type        string `json:"type"`
	WifiRssiDbm *int   `json:"wifi_rssi_dbm,omitempty"`
	FreeHeapKb  *int   `json:"free_heap_kb,omitempty"`
	UptimeSec   *int   `json:"uptime_sec,omitempty"`
	Firmware    string `json:"firmware,omitempty"`
	IP          string `json:"ip,omitempty"`
	SSID        string `json:"ssid,omitempty"`
}

type setIntervalPayload struct {
	IntervalSec int `json:"interval_sec"`
	Sensors     *struct {
		IntervalSec int `json:"interval_sec"`
	} `json:"sensors"`
	Internal *struct {
		IntervalSec int `json:"interval_sec"`
	} `json:"internal"`
}

func main() {
	configPath := flag.String("config", "config.yaml", "Device config.yaml")
	flag.Parse()

	cfg, priv, err := loadConfig(*configPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	wsURL := cfg.API.WebsocketURL
	if wsURL == "" {
		log.Fatal("api.websocket_url is required")
	}
	if !cfg.Telemetry.Sensors.Enabled && !cfg.Telemetry.Internal.Enabled {
		log.Fatal("enable telemetry.sensors and/or telemetry.internal in config")
	}

	log.Printf(
		"device %s → %s (sensors=%v/%ds internal=%v/%ds)",
		cfg.Device.ID,
		wsURL,
		cfg.Telemetry.Sensors.Enabled,
		normalizeIntervalSec(cfg.Telemetry.Sensors.IntervalSec, 60),
		cfg.Telemetry.Internal.Enabled,
		normalizeIntervalSec(cfg.Telemetry.Internal.IntervalSec, 60),
	)

	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)

	for {
		err := runSession(wsURL, cfg, priv, interrupt)
		if err == errInterrupted {
			log.Println("bye")
			return
		}
		log.Printf("session ended: %v; reconnecting in 3s", err)
		select {
		case <-interrupt:
			log.Println("bye")
			return
		case <-time.After(3 * time.Second):
		}
	}
}

var errInterrupted = fmt.Errorf("interrupted")
var errReboot = fmt.Errorf("reboot")

func loadConfig(path string) (*DeviceConfig, ed25519.PrivateKey, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	var cfg DeviceConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, nil, err
	}
	if cfg.Device.ID == "" {
		return nil, nil, fmt.Errorf("device.id is required")
	}
	if cfg.API.Auth.PrivateKeyPKCS8 == "" {
		return nil, nil, fmt.Errorf("api.auth.private_key_pkcs8 is required")
	}

	privDER, err := base64.StdEncoding.DecodeString(cfg.API.Auth.PrivateKeyPKCS8)
	if err != nil {
		return nil, nil, fmt.Errorf("decode private key: %w", err)
	}
	key, err := x509.ParsePKCS8PrivateKey(privDER)
	if err != nil {
		return nil, nil, fmt.Errorf("parse private key: %w", err)
	}
	priv, ok := key.(ed25519.PrivateKey)
	if !ok {
		return nil, nil, fmt.Errorf("private key is not Ed25519")
	}
	return &cfg, priv, nil
}

func normalizeIntervalSec(sec, fallback int) int {
	if sec <= 0 {
		return fallback
	}
	if sec < 5 {
		return 5
	}
	return sec
}

func runSession(endpoint string, cfg *DeviceConfig, priv ed25519.PrivateKey, interrupt <-chan os.Signal) error {
	conn, _, err := websocket.DefaultDialer.Dial(endpoint, nil)
	if err != nil {
		return err
	}
	defer conn.Close()

	_, raw, err := conn.ReadMessage()
	if err != nil {
		return err
	}
	var challenge challengeFrame
	if err := json.Unmarshal(raw, &challenge); err != nil || challenge.Type != "challenge" || challenge.Nonce == "" {
		return fmt.Errorf("expected challenge, got %s", string(raw))
	}

	deviceID := cfg.Device.ID
	msg := fmt.Sprintf("v1|%s|%s", deviceID, challenge.Nonce)
	sig := ed25519.Sign(priv, []byte(msg))
	if err := conn.WriteJSON(authFrame{
		Type:      "auth",
		DeviceID:  deviceID,
		Signature: base64.StdEncoding.EncodeToString(sig),
	}); err != nil {
		return err
	}
	log.Println("authenticated")

	bootAt := time.Now().UTC()
	var writeMu sync.Mutex
	writeJSON := func(v any) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		return conn.WriteJSON(v)
	}

	if err := sendLog(writeJSON, "info", "auth", "device online", map[string]any{
		"device_id": deviceID,
		"name":      cfg.Device.Name,
		"location":  cfg.Device.Location,
		"firmware":  firmwareVersion,
	}); err != nil {
		return err
	}

	sensorsEnabled := cfg.Telemetry.Sensors.Enabled
	internalEnabled := cfg.Telemetry.Internal.Enabled
	sensorEvery := time.Duration(normalizeIntervalSec(cfg.Telemetry.Sensors.IntervalSec, 60)) * time.Second
	internalEvery := time.Duration(normalizeIntervalSec(cfg.Telemetry.Internal.IntervalSec, 60)) * time.Second

	type tickKind int
	const (
		tickSensor tickKind = iota
		tickInternal
		tickPing
	)
	ticks := make(chan tickKind, 8)
	resetSensor := make(chan time.Duration, 1)
	resetInternal := make(chan time.Duration, 1)
	sessionDone := make(chan struct{})
	defer close(sessionDone)

	startTicker := func(kind tickKind, every time.Duration, resets <-chan time.Duration, enabled bool) {
		go func() {
			if !enabled || every <= 0 {
				every = time.Hour * 24 * 365
			}
			t := time.NewTicker(every)
			defer t.Stop()
			// Immediate first sample when enabled.
			if enabled {
				select {
				case ticks <- kind:
				case <-sessionDone:
					return
				}
			}
			for {
				select {
				case <-sessionDone:
					return
				case next := <-resets:
					if next > 0 {
						t.Reset(next)
					}
				case <-t.C:
					if !enabled {
						continue
					}
					select {
					case ticks <- kind:
					case <-sessionDone:
						return
					}
				}
			}
		}()
	}

	startTicker(tickSensor, sensorEvery, resetSensor, sensorsEnabled)
	startTicker(tickInternal, internalEvery, resetInternal, internalEnabled)
	startTicker(tickPing, 30*time.Second, nil, true)

	done := make(chan error, 1)
	go func() {
		for {
			_, raw, err := conn.ReadMessage()
			if err != nil {
				done <- err
				return
			}
			var env envelope
			if err := json.Unmarshal(raw, &env); err != nil {
				continue
			}
			switch env.Type {
			case "command":
				var cmd commandFrame
				if err := json.Unmarshal(raw, &cmd); err != nil || cmd.ID == "" || cmd.Name == "" {
					continue
				}
				log.Printf("command: %s (%s)", cmd.Name, cmd.ID)
				_ = sendLog(writeJSON, "info", "device", "command received", map[string]any{
					"command":    cmd.Name,
					"command_id": cmd.ID,
				})

				// Mimic MCU processing latency before command_result.
				time.Sleep(time.Duration(20+rand.Intn(60)) * time.Millisecond)

				result, reboot := handleCommand(cmd, bootAt, &sensorEvery, &internalEvery, resetSensor, resetInternal)
				if err := writeJSON(result); err != nil {
					done <- err
					return
				}
				log.Printf("command_result: %s ok=%v err=%q", cmd.Name, result.OK, result.Error)
				_ = sendLog(writeJSON, resultLogLevel(result), "device", "command completed", map[string]any{
					"command":    cmd.Name,
					"command_id": cmd.ID,
					"ok":         result.OK,
					"error":      result.Error,
					"payload":    result.Payload,
				})
				if reboot {
					_ = sendLog(writeJSON, "info", "device", "rebooting", nil)
					done <- errReboot
					return
				}

			case "ping":
				// Application-level RTT probe from server — echo id/ts on pong.
				var ping pingPongFrame
				_ = json.Unmarshal(raw, &ping)
				if err := writeJSON(pingPongFrame{Type: "pong", ID: ping.ID, TS: ping.TS}); err != nil {
					done <- err
					return
				}

			case "pong":
				// Reply to our keepalive ping.
			case "error":
				log.Printf("server error: %s", string(raw))
			}
		}
	}()

	for {
		select {
		case <-interrupt:
			_ = sendLog(writeJSON, "info", "auth", "device disconnecting", nil)
			_ = conn.WriteMessage(
				websocket.CloseMessage,
				websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""),
			)
			return errInterrupted
		case err := <-done:
			if err == errReboot {
				time.Sleep(1500 * time.Millisecond)
			}
			return err
		case kind := <-ticks:
			switch kind {
			case tickSensor:
				if err := sendTelemetry(writeJSON); err != nil {
					return err
				}
			case tickInternal:
				if err := sendInternalTelemetry(writeJSON, cfg, bootAt); err != nil {
					return err
				}
			case tickPing:
				if err := writeJSON(pingPongFrame{
					Type: "ping",
					ID:   fmt.Sprintf("keepalive-%d", time.Now().UnixMilli()),
					TS:   time.Now().UnixMilli(),
				}); err != nil {
					return err
				}
			}
		}
	}
}

func handleCommand(
	cmd commandFrame,
	bootAt time.Time,
	sensorEvery, internalEvery *time.Duration,
	resetSensor, resetInternal chan<- time.Duration,
) (commandResultFrame, bool) {
	result := commandResultFrame{Type: "command_result", ID: cmd.ID, OK: true}

	switch cmd.Name {
	case "ping":
		rssi := -45 - rand.Intn(35)
		heap := 180 + rand.Intn(40)
		result.Payload = map[string]any{
			"pong":          true,
			"firmware":      firmwareVersion,
			"uptime_sec":    int(time.Since(bootAt).Seconds()),
			"wifi_rssi_dbm": rssi,
			"free_heap_kb":  heap,
			"ts":            time.Now().UTC().Format(time.RFC3339Nano),
		}
		return result, false

	case "reboot":
		result.Payload = map[string]any{
			"rebooting": true,
			"delay_ms":  1500,
		}
		return result, true

	case "set_telemetry_interval":
		var p setIntervalPayload
		if len(cmd.Payload) > 0 {
			if err := json.Unmarshal(cmd.Payload, &p); err != nil {
				result.OK = false
				result.Error = "invalid payload"
				return result, false
			}
		}
		changed := false
		if p.Sensors != nil && p.Sensors.IntervalSec > 0 {
			*sensorEvery = time.Duration(normalizeIntervalSec(p.Sensors.IntervalSec, 60)) * time.Second
			select {
			case resetSensor <- *sensorEvery:
			default:
			}
			changed = true
		} else if p.IntervalSec > 0 {
			*sensorEvery = time.Duration(normalizeIntervalSec(p.IntervalSec, 60)) * time.Second
			select {
			case resetSensor <- *sensorEvery:
			default:
			}
			changed = true
		}
		if p.Internal != nil && p.Internal.IntervalSec > 0 {
			*internalEvery = time.Duration(normalizeIntervalSec(p.Internal.IntervalSec, 60)) * time.Second
			select {
			case resetInternal <- *internalEvery:
			default:
			}
			changed = true
		}
		if !changed {
			result.OK = false
			result.Error = "interval_sec required"
			return result, false
		}
		result.Payload = map[string]any{
			"sensors_interval_sec":  int(sensorEvery.Seconds()),
			"internal_interval_sec": int(internalEvery.Seconds()),
		}
		return result, false

	default:
		result.OK = false
		result.Error = "unknown command"
		return result, false
	}
}

func resultLogLevel(r commandResultFrame) string {
	if r.OK {
		return "info"
	}
	return "warn"
}

func sendTelemetry(writeJSON func(any) error) error {
	now := time.Now().UTC()
	t := float64(now.Unix()%3600) / 3600 * 2 * math.Pi
	// Small noise so consecutive samples aren't a pure sine.
	noise := func(amp float64) float64 { return (rand.Float64()*2 - 1) * amp }
	frame := telemetryFrame{
		Type:                "telemetry",
		RecordedAt:          now,
		TemperatureC:        round1(22.5 + 3*math.Sin(t) + noise(0.15)),
		RelativeHumidityPct: round1(clamp(55+10*math.Cos(t*0.7)+noise(0.8), 5, 99)),
		PressureHpa:         round1(1012 + 2*math.Sin(t*0.3) + noise(0.2)),
		LightLevel:          int(clamp(800+400*math.Sin(t*1.2)+noise(25), 0, 4095)),
	}
	if err := writeJSON(frame); err != nil {
		return err
	}
	log.Printf("telemetry temp=%.1fC humidity=%.0f%% pressure=%.1fhPa light=%d",
		frame.TemperatureC, frame.RelativeHumidityPct, frame.PressureHpa, frame.LightLevel)
	return nil
}

func sendInternalTelemetry(writeJSON func(any) error, cfg *DeviceConfig, bootAt time.Time) error {
	uptime := int(time.Since(bootAt).Seconds())
	rssi := -45 - rand.Intn(35) // -45..-79 dBm
	heap := 180 + rand.Intn(40) // fake free heap KB
	ssid := cfg.WiFi.SSID
	if ssid == "" {
		ssid = "WeatherLab-IoT"
	}
	// Live snapshot upsert (RTT is measured server-side via WS ping/pong).
	if err := writeJSON(statusFrame{
		Type:        "status",
		WifiRssiDbm: &rssi,
		FreeHeapKb:  &heap,
		UptimeSec:   &uptime,
		Firmware:    firmwareVersion,
		IP:          "192.168.1.50",
		SSID:        ssid,
	}); err != nil {
		return err
	}
	fields := map[string]any{
		"kind":          "internal",
		"firmware":      firmwareVersion,
		"uptime_sec":    uptime,
		"wifi_rssi_dbm": rssi,
		"free_heap_kb":  heap,
		"wifi_ssid":     ssid,
	}
	if err := sendLog(writeJSON, "info", "internal", "node health", fields); err != nil {
		return err
	}
	log.Printf("status uptime=%ds rssi=%ddBm heap=%dKB ssid=%s", uptime, rssi, heap, ssid)
	return nil
}

func sendLog(writeJSON func(any) error, level, source, message string, fields map[string]any) error {
	return writeJSON(logFrame{
		Type:       "log",
		RecordedAt: time.Now().UTC(),
		Level:      level,
		Source:     source,
		Message:    message,
		Fields:     fields,
	})
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
