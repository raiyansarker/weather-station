package ws

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/gofiber/contrib/websocket"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/raiyan/weather-station/api/database"
	"github.com/raiyan/weather-station/api/fleetlog"
	"github.com/raiyan/weather-station/api/hub"
)

const challengeTTL = 60 * time.Second

const weakRssiThresholdDbm = -75

// Handler serves the device WebSocket protocol.
type Handler struct {
	Queries *database.Queries
	Hub     *hub.Hub
	// RequireAuth verifies the Ed25519 signature on the `auth` frame. When it
	// is false (the default, INGEST_REQUIRE_AUTH unset) the frame only names the
	// device: ingest is open to anyone who knows an active device ID.
	RequireAuth bool
}

// Upgrade middleware locals marker is set in main before websocket.New.
func (h *Handler) Handle(c *websocket.Conn) {
	conn := &hub.Conn{WS: c}
	defer func() {
		h.Hub.Unregister(conn)
		_ = c.Close()
	}()

	nonce, err := randomNonce()
	if err != nil {
		log.Printf("ws: nonce: %v", err)
		return
	}
	expires := time.Now().UTC().Add(challengeTTL)
	if err := conn.WriteJSON(ChallengeFrame{
		Type:      TypeChallenge,
		Nonce:     nonce,
		ExpiresAt: expires,
	}); err != nil {
		return
	}

	authenticated := false
	var deviceID string

	for {
		_, raw, err := c.ReadMessage()
		if err != nil {
			return
		}
		// Any inbound frame — pong, telemetry, status, log — proves the device
		// is alive. The hub times liveness from here: a powered-off device
		// leaves the socket open without a FIN.
		conn.Touch()

		var env Envelope
		if err := json.Unmarshal(raw, &env); err != nil {
			_ = conn.WriteJSON(ErrorFrame{Type: TypeError, Message: "invalid json"})
			continue
		}

		switch env.Type {
		case TypePing:
			// Device keepalive — echo pong (preserve id/ts if present).
			var frame PingPongFrame
			_ = json.Unmarshal(raw, &frame)
			_ = conn.WriteJSON(PingPongFrame{Type: TypePong, ID: frame.ID, TS: frame.TS})

		case TypeAuth:
			if authenticated {
				_ = conn.WriteJSON(ErrorFrame{Type: TypeError, Message: "already authenticated"})
				continue
			}
			var frame AuthFrame
			if err := json.Unmarshal(raw, &frame); err != nil || frame.DeviceID == "" {
				_ = conn.WriteJSON(ErrorFrame{Type: TypeError, Message: "invalid auth frame"})
				continue
			}
			device, err := h.Queries.GetDeviceByDeviceID(context.Background(), frame.DeviceID)
			if err != nil {
				_ = conn.WriteJSON(ErrorFrame{Type: TypeError, Message: "unknown device"})
				return
			}
			if device.Status != "active" {
				_ = conn.WriteJSON(ErrorFrame{Type: TypeError, Message: "device not active"})
				return
			}
			if err := verifyIngestAuth(h.RequireAuth, device.PublicKeySpki, frame.DeviceID, nonce,
				frame.Signature, expires, time.Now()); err != nil {
				if errors.Is(err, errAuthExpired) {
					_ = conn.WriteJSON(ErrorFrame{Type: TypeError, Message: "challenge expired"})
					return
				}
				if errors.Is(err, errAuthMissingSignature) {
					_ = conn.WriteJSON(ErrorFrame{Type: TypeError, Message: "invalid auth frame"})
					continue
				}
				fleetlog.Entry(context.Background(), h.Queries, "error", "auth",
					"WS auth signature verification failed", &device.ID, nil)
				_ = conn.WriteJSON(ErrorFrame{Type: TypeError, Message: "auth failed"})
				return
			}
			// Hub and readings key off the ULID primary key; auth still signs with device_id.
			deviceID = device.ID
			authenticated = true
			h.Hub.Register(deviceID, conn)
			_ = h.Queries.UpdateDeviceLastSeen(context.Background(), deviceID)
			// A reconnect resolves the outage: leaving "Device offline" open
			// after the device is back would bury live alerts under dead ones.
			if _, err := h.Queries.ResolveOpenFleetAlerts(context.Background(), database.ResolveOpenFleetAlertsParams{
				Title:    "Device offline",
				DeviceID: pgtype.Text{String: deviceID, Valid: true},
			}); err != nil {
				log.Printf("ws: resolve offline alert %s: %v", deviceID, err)
			}
			if _, err := h.Queries.InsertFleetAlert(context.Background(), database.InsertFleetAlertParams{
				DeviceID: pgtype.Text{String: deviceID, Valid: true},
				Severity: "info",
				Title:    "Device back online",
				Detail:   fmt.Sprintf("%s reconnected %s.", device.Name, h.authDetail()),
			}); err != nil {
				log.Printf("ws: insert online alert %s: %v", deviceID, err)
			}

		case TypeTelemetry:
			if !authenticated {
				_ = conn.WriteJSON(ErrorFrame{Type: TypeError, Message: "not authenticated"})
				continue
			}
			var frame TelemetryFrame
			if err := json.Unmarshal(raw, &frame); err != nil {
				_ = conn.WriteJSON(ErrorFrame{Type: TypeError, Message: "invalid telemetry"})
				continue
			}
			recordedAt := frame.RecordedAt
			if recordedAt.IsZero() {
				recordedAt = time.Now().UTC()
			}
			_, err := h.Queries.InsertWeatherReading(context.Background(), database.InsertWeatherReadingParams{
				RecordedAt:          pgtype.Timestamptz{Time: recordedAt, Valid: true},
				DeviceID:            deviceID,
				TemperatureC:        frame.TemperatureC,
				RelativeHumidityPct: frame.RelativeHumidityPct,
				PressureHpa:         frame.PressureHpa,
				LightLevel:          int32(frame.LightLevel),
			})
			if err != nil {
				log.Printf("ws: insert telemetry %s: %v", deviceID, err)
				_ = conn.WriteJSON(ErrorFrame{Type: TypeError, Message: "failed to save telemetry"})
				continue
			}
			_ = h.Queries.UpdateDeviceLastSeen(context.Background(), deviceID)

		case TypeLog:
			if !authenticated {
				_ = conn.WriteJSON(ErrorFrame{Type: TypeError, Message: "not authenticated"})
				continue
			}
			var frame LogFrame
			if err := json.Unmarshal(raw, &frame); err != nil || frame.Message == "" {
				_ = conn.WriteJSON(ErrorFrame{Type: TypeError, Message: "invalid log frame"})
				continue
			}
			level := normalizeLogLevel(frame.Level)
			source := frame.Source
			if source == "" {
				source = "device"
			}
			recordedAt := frame.RecordedAt
			if recordedAt.IsZero() {
				recordedAt = time.Now().UTC()
			}
			fields := frame.Fields
			if len(fields) == 0 {
				fields = json.RawMessage(`{}`)
			}
			_, err := h.Queries.InsertDeviceLog(context.Background(), database.InsertDeviceLogParams{
				RecordedAt: pgtype.Timestamptz{Time: recordedAt, Valid: true},
				DeviceID:   pgtype.Text{String: deviceID, Valid: true},
				Level:      level,
				Source:     source,
				Message:    frame.Message,
				Fields:     string(fields),
			})
			if err != nil {
				log.Printf("ws: insert log %s: %v", deviceID, err)
				_ = conn.WriteJSON(ErrorFrame{Type: TypeError, Message: "failed to save log"})
				continue
			}
			_ = h.Queries.UpdateDeviceLastSeen(context.Background(), deviceID)

		case TypeStatus:
			if !authenticated {
				_ = conn.WriteJSON(ErrorFrame{Type: TypeError, Message: "not authenticated"})
				continue
			}
			var frame StatusFrame
			if err := json.Unmarshal(raw, &frame); err != nil {
				_ = conn.WriteJSON(ErrorFrame{Type: TypeError, Message: "invalid status frame"})
				continue
			}
			prev, prevErr := h.Queries.GetDeviceByID(context.Background(), deviceID)
			params := database.UpdateDeviceStatusParams{ID: deviceID}
			if frame.WifiRssiDbm != nil {
				params.WifiRssiDbm = pgtype.Int4{Int32: int32(*frame.WifiRssiDbm), Valid: true}
			}
			if frame.FreeHeapKb != nil {
				params.FreeHeapKb = pgtype.Int4{Int32: int32(*frame.FreeHeapKb), Valid: true}
			}
			if frame.UptimeSec != nil {
				params.UptimeSec = pgtype.Int4{Int32: int32(*frame.UptimeSec), Valid: true}
			}
			if frame.Firmware != "" {
				params.Firmware = pgtype.Text{String: frame.Firmware, Valid: true}
			}
			if frame.IP != "" {
				params.Ip = pgtype.Text{String: frame.IP, Valid: true}
			}
			if frame.SSID != "" {
				params.Ssid = pgtype.Text{String: frame.SSID, Valid: true}
			}
			if err := h.Queries.UpdateDeviceStatus(context.Background(), params); err != nil {
				log.Printf("ws: update status %s: %v", deviceID, err)
				_ = conn.WriteJSON(ErrorFrame{Type: TypeError, Message: "failed to save status"})
				continue
			}
			if _, err := h.Queries.InsertDeviceBeacon(context.Background(), database.InsertDeviceBeaconParams{
				DeviceID:    deviceID,
				WifiRssiDbm: params.WifiRssiDbm,
				FreeHeapKb:  params.FreeHeapKb,
				UptimeSec:   params.UptimeSec,
				Firmware:    params.Firmware,
				Ip:          params.Ip,
				Ssid:        params.Ssid,
			}); err != nil {
				log.Printf("ws: insert beacon %s: %v", deviceID, err)
			}
			if frame.WifiRssiDbm != nil && *frame.WifiRssiDbm < weakRssiThresholdDbm &&
				!(prevErr == nil && prev.WifiRssiDbm.Valid && prev.WifiRssiDbm.Int32 < int32(weakRssiThresholdDbm)) {
				if _, err := h.Queries.InsertFleetAlert(context.Background(), database.InsertFleetAlertParams{
					DeviceID: pgtype.Text{String: deviceID, Valid: true},
					Severity: "warning",
					Title:    "Weak Wi-Fi signal",
					Detail:   fmt.Sprintf("RSSI %d dBm reported (threshold %d dBm).", *frame.WifiRssiDbm, weakRssiThresholdDbm),
				}); err != nil {
					log.Printf("ws: insert weak rssi alert %s: %v", deviceID, err)
				}
			}
			// Append RSSI sample for historical chart (snapshot still upserts on devices).
			if frame.WifiRssiDbm != nil {
				ssid := frame.SSID
				if ssid == "" {
					ssid = ""
				}
				if _, err := h.Queries.InsertWifiReading(context.Background(), database.InsertWifiReadingParams{
					RecordedAt: pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
					DeviceID:   deviceID,
					RssiDbm:    int32(*frame.WifiRssiDbm),
					Ssid:       ssid,
				}); err != nil {
					log.Printf("ws: insert wifi reading %s: %v", deviceID, err)
				}
			}

		case TypeCommandResult:
			if !authenticated {
				_ = conn.WriteJSON(ErrorFrame{Type: TypeError, Message: "not authenticated"})
				continue
			}
			var frame CommandResultFrame
			if err := json.Unmarshal(raw, &frame); err == nil {
				level := "info"
				if !frame.OK {
					level = "error"
				}
				msg := "Command " + frame.ID + " executed successfully"
				if !frame.OK {
					msg = "Command " + frame.ID + " failed: " + frame.Error
				}
				fields := map[string]any{
					"command_id": frame.ID,
					"ok":         frame.OK,
					"error":      frame.Error,
				}
				// Server-measured round trip for this command, so the admin
				// panel can show the latency instead of a bare "acked".
				if rtt, ok := h.Hub.TakeCommandRTT(frame.ID); ok {
					fields["command_rtt_ms"] = rtt
				}
				if len(frame.Payload) > 0 {
					fields["payload"] = json.RawMessage(frame.Payload)
				}
				fleetlog.Entry(context.Background(), h.Queries, level, "device", msg, &deviceID, fields)
			} else {
				log.Printf("ws: command_result from %s: %s", deviceID, string(raw))
			}

		case TypePong:
			if !authenticated {
				continue
			}
			var frame PingPongFrame
			if err := json.Unmarshal(raw, &frame); err != nil {
				continue
			}
			rtt, ok := measureRTT(h.Hub, deviceID, frame)
			if !ok {
				continue
			}
			h.Hub.SetRTT(deviceID, rtt)
			_ = h.Queries.UpdateDeviceRTT(context.Background(), database.UpdateDeviceRTTParams{
				ID:    deviceID,
				RttMs: pgtype.Int4{Int32: int32(rtt), Valid: true},
			})
			if _, err := h.Queries.InsertDevicePing(context.Background(), database.InsertDevicePingParams{
				DeviceID:  deviceID,
				LatencyMs: int32(rtt),
			}); err != nil {
				log.Printf("ws: insert ping sample %s: %v", deviceID, err)
			}

		default:
			_ = conn.WriteJSON(ErrorFrame{Type: TypeError, Message: "unknown type"})
		}
	}
}

// measureRTT resolves a pong to a round trip. The server's own probe
// timing wins: firmware with a 32-bit long cannot hold a millisecond
// timestamp and echoes ts 0, which must not discard the sample. The
// echoed ts is only a fallback for peers that do carry it, and a value
// beyond MaxProbeRTT is rejected either way — that is a buffered frame
// delivered minutes late after the device came back, not a latency.
func measureRTT(h *hub.Hub, deviceID string, frame PingPongFrame) (int64, bool) {
	if rtt, ok := h.TakeProbeRTT(deviceID, frame.ID); ok {
		return clampRTT(rtt), true
	}
	if frame.TS == 0 {
		return 0, false
	}
	rtt := time.Now().UnixMilli() - frame.TS
	if rtt < 0 || rtt > hub.MaxProbeRTT.Milliseconds() {
		return 0, false
	}
	return clampRTT(rtt), true
}

func clampRTT(rtt int64) int64 {
	const maxInt32 = int64(^uint32(0) >> 1)
	if rtt > maxInt32 {
		return maxInt32
	}
	return rtt
}

// Errors verifyIngestAuth returns. They are distinguished by the handler so a
// missing signature costs a retry rather than a dropped connection.
var (
	errAuthExpired          = errors.New("challenge expired")
	errAuthMissingSignature = errors.New("signature missing")
)

// verifyIngestAuth applies the configured ingest policy. With requireAuth off
// the frame merely names the device: there is nothing to replay and nothing to
// check, so the nonce and its expiry are ignored along with the signature.
func verifyIngestAuth(requireAuth bool, publicKeySpki, deviceID, nonce, signature string, expires, now time.Time) error {
	if !requireAuth {
		return nil
	}
	if now.After(expires) {
		return errAuthExpired
	}
	if signature == "" {
		return errAuthMissingSignature
	}
	return VerifyAuthSignature(publicKeySpki, deviceID, nonce, signature)
}

// authDetail finishes "reconnected ..." in the online alert, so the log says
// which ingest policy the session came in under.
func (h *Handler) authDetail() string {
	if h.RequireAuth {
		return "and authenticated"
	}
	return "with ingest authentication disabled"
}

func randomNonce() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func normalizeLogLevel(level string) string {
	switch level {
	case "debug", "info", "warn", "error":
		return level
	default:
		return "info"
	}
}
