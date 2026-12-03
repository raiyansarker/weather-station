package admin

import (
	"context"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/raiyan/weather-station/api/database"
	"github.com/raiyan/weather-station/api/models"
)

func pgUUID(b [16]byte) string {
	if u, err := uuid.FromBytes(b[:]); err == nil {
		return u.String()
	}
	return ""
}

func intPtr(v pgtype.Int4) *int {
	if !v.Valid {
		return nil
	}
	n := int(v.Int32)
	return &n
}

func textPtr(v pgtype.Text) *string {
	if !v.Valid {
		return nil
	}
	s := v.String
	return &s
}

func toFleetAlert(r database.FleetAlert) models.FleetAlert {
	deviceID := ""
	if r.DeviceID.Valid {
		deviceID = r.DeviceID.String
	}
	return models.FleetAlert{
		ID:           pgUUID(r.ID.Bytes),
		CreatedAt:    r.CreatedAt.Time,
		DeviceID:     deviceID,
		Severity:     r.Severity,
		Title:        r.Title,
		Detail:       r.Detail,
		Acknowledged: r.Acknowledged,
	}
}

func toDeviceBeacon(r database.DeviceBeacon) models.DeviceBeacon {
	return models.DeviceBeacon{
		ID:          pgUUID(r.ID.Bytes),
		DeviceID:    r.DeviceID,
		RecordedAt:  r.RecordedAt.Time,
		WifiRssiDbm: intPtr(r.WifiRssiDbm),
		FreeHeapKb:  intPtr(r.FreeHeapKb),
		UptimeSec:   intPtr(r.UptimeSec),
		Firmware:    textPtr(r.Firmware),
		IP:          textPtr(r.Ip),
		SSID:        textPtr(r.Ssid),
	}
}

func toDevicePing(r database.DevicePing) models.DevicePing {
	return models.DevicePing{
		ID:         pgUUID(r.ID.Bytes),
		DeviceID:   r.DeviceID,
		RecordedAt: r.RecordedAt.Time,
		LatencyMs:  int(r.LatencyMs),
	}
}

func (h *Handler) ListAlerts(c *fiber.Ctx) error {
	params := database.ListFleetAlertsParams{LimitCount: 50}
	if v := c.Query("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 500 {
			params.LimitCount = int32(n)
		}
	}
	if v := c.Query("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			params.OffsetCount = int32(n)
		}
	}
	if v := c.Query("acknowledged"); v == "true" || v == "false" {
		params.Acknowledged = pgtype.Bool{Bool: v == "true", Valid: true}
	}
	if v := c.Query("severity"); v != "" {
		params.Severity = pgtype.Text{String: v, Valid: true}
	}
	alerts, err := h.Queries.ListFleetAlerts(c.Context(), params)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(models.ErrorResponse{
			Error: "Failed to list alerts",
			Code:  fiber.StatusInternalServerError,
		})
	}
	total, err := h.Queries.CountFleetAlerts(c.Context(), database.CountFleetAlertsParams{
		Acknowledged: params.Acknowledged,
		Severity:     params.Severity,
	})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(models.ErrorResponse{
			Error: "Failed to count alerts",
			Code:  fiber.StatusInternalServerError,
		})
	}
	openCount, err := h.Queries.CountOpenFleetAlerts(c.Context())
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(models.ErrorResponse{
			Error: "Failed to count open alerts",
			Code:  fiber.StatusInternalServerError,
		})
	}
	items := make([]models.FleetAlert, 0, len(alerts))
	for _, a := range alerts {
		items = append(items, toFleetAlert(a))
	}
	return c.JSON(models.FleetAlertList{Items: items, OpenCount: openCount, Total: total})
}

func (h *Handler) AckAlert(c *fiber.Ctx) error {
	id := c.Params("id")
	uid, err := uuid.Parse(id)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(models.ErrorResponse{
			Error: "Invalid alert id",
			Code:  fiber.StatusBadRequest,
		})
	}
	var bytes [16]byte
	copy(bytes[:], uid[:])
	if err := h.Queries.AcknowledgeFleetAlert(c.Context(), pgtype.UUID{Bytes: bytes, Valid: true}); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(models.ErrorResponse{
			Error: "Failed to acknowledge alert",
			Code:  fiber.StatusInternalServerError,
		})
	}
	return c.SendStatus(http.StatusNoContent)
}

func (h *Handler) ListBeacons(c *fiber.Ctx) error {
	params := database.ListRecentBeaconsParams{LimitCount: 30}
	if v := c.Query("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 500 {
			params.LimitCount = int32(n)
		}
	}
	if v := c.Query("from"); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			params.FromTime = pgtype.Timestamptz{Time: t, Valid: true}
		}
	}
	beacons, err := h.Queries.ListRecentBeacons(c.Context(), params)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(models.ErrorResponse{
			Error: "Failed to list beacons",
			Code:  fiber.StatusInternalServerError,
		})
	}
	items := make([]models.DeviceBeacon, 0, len(beacons))
	for _, b := range beacons {
		items = append(items, toDeviceBeacon(b))
	}
	return c.JSON(items)
}

func (h *Handler) ListPings(c *fiber.Ctx) error {
	params := database.ListRecentPingsParams{LimitCount: 500}
	if v := c.Query("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 5000 {
			params.LimitCount = int32(n)
		}
	}
	if v := c.Query("device_id"); v != "" {
		params.DeviceID = pgtype.Text{String: v, Valid: true}
	}
	if v := c.Query("from"); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			params.FromTime = pgtype.Timestamptz{Time: t, Valid: true}
		}
	}
	pings, err := h.Queries.ListRecentPings(c.Context(), params)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(models.ErrorResponse{
			Error: "Failed to list pings",
			Code:  fiber.StatusInternalServerError,
		})
	}
	items := make([]models.DevicePing, 0, len(pings))
	for _, p := range pings {
		items = append(items, toDevicePing(p))
	}
	return c.JSON(items)
}

func (h *Handler) SweepOfflineAlerts(offlineAfter time.Duration) {
	devices, err := h.Queries.ListDevices(context.Background())
	if err != nil {
		log.Printf("alerts: sweep list devices: %v", err)
		return
	}
	cutoff := time.Now().Add(-offlineAfter)
	for _, d := range devices {
		if h.Hub.IsOnline(d.ID) {
			continue
		}
		if d.LastSeenAt.Valid && d.LastSeenAt.Time.After(cutoff) {
			continue
		}
		has, err := h.Queries.HasOpenAlert(context.Background(), database.HasOpenAlertParams{
			DeviceID: pgtype.Text{String: d.ID, Valid: true},
			Title:    "Device offline",
		})
		if err != nil {
			log.Printf("alerts: sweep has open alert %s: %v", d.ID, err)
			continue
		}
		if has {
			continue
		}
		detail := "No heartbeat or connection for over " + offlineAfter.String() + "."
		if d.LastSeenAt.Valid {
			detail = "Last seen " + d.LastSeenAt.Time.Format(time.RFC3339) + "."
		}
		if _, err := h.Queries.InsertFleetAlert(context.Background(), database.InsertFleetAlertParams{
			DeviceID: pgtype.Text{String: d.ID, Valid: true},
			Severity: "critical",
			Title:    "Device offline",
			Detail:   detail,
		}); err != nil {
			log.Printf("alerts: insert offline alert %s: %v", d.ID, err)
		}
	}
}
