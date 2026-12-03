package ws

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"log"
	"time"

	"github.com/gofiber/contrib/websocket"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/raiyan/weather-station/api/database"
	"github.com/raiyan/weather-station/api/hub"
)

const challengeTTL = 60 * time.Second

// Handler serves the device WebSocket protocol.
type Handler struct {
	Queries *database.Queries
	Hub     *hub.Hub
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
			if time.Now().After(expires) {
				_ = conn.WriteJSON(ErrorFrame{Type: TypeError, Message: "challenge expired"})
				return
			}
			var frame AuthFrame
			if err := json.Unmarshal(raw, &frame); err != nil || frame.DeviceID == "" || frame.Signature == "" {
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
			if err := VerifyAuthSignature(device.PublicKeySpki, frame.DeviceID, nonce, frame.Signature); err != nil {
				_ = conn.WriteJSON(ErrorFrame{Type: TypeError, Message: "auth failed"})
				return
			}
			// Hub and readings key off the ULID primary key; auth still signs with device_id.
			deviceID = device.ID
			authenticated = true
			h.Hub.Register(deviceID, conn)
			_ = h.Queries.UpdateDeviceLastSeen(context.Background(), deviceID)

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
				DeviceID:   deviceID,
				Level:      level,
				Source:     source,
				Message:    frame.Message,
				Fields:     []byte(fields),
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
			log.Printf("ws: command_result from %s: %s", deviceID, string(raw))

		case TypePong:
			if !authenticated {
				continue
			}
			var frame PingPongFrame
			if err := json.Unmarshal(raw, &frame); err != nil || frame.TS == 0 {
				continue
			}
			rtt := time.Now().UnixMilli() - frame.TS
			if rtt < 0 {
				continue
			}
			if rtt > int64(^uint32(0)>>1) {
				rtt = int64(^uint32(0) >> 1)
			}
			_ = h.Queries.UpdateDeviceRTT(context.Background(), database.UpdateDeviceRTTParams{
				ID:    deviceID,
				RttMs: pgtype.Int4{Int32: int32(rtt), Valid: true},
			})

		default:
			_ = conn.WriteJSON(ErrorFrame{Type: TypeError, Message: "unknown type"})
		}
	}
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
