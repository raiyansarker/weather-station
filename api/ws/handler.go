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
			_ = conn.WriteJSON(PingPongFrame{Type: TypePong})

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
			device, err := h.Queries.GetDeviceByID(context.Background(), frame.DeviceID)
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
			deviceID = frame.DeviceID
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

		case TypeCommandResult:
			if !authenticated {
				_ = conn.WriteJSON(ErrorFrame{Type: TypeError, Message: "not authenticated"})
				continue
			}
			// Acknowledged; no persistence in v1.
			log.Printf("ws: command_result from %s: %s", deviceID, string(raw))

		case TypePong:
			// ignore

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
