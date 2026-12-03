package admin

import (
	"errors"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/oklog/ulid/v2"
	"github.com/raiyan/weather-station/api/database"
	"github.com/raiyan/weather-station/api/hub"
	"github.com/raiyan/weather-station/api/models"
	"github.com/raiyan/weather-station/api/ws"
)

// Handler serves admin HTTP endpoints.
type Handler struct {
	Queries *database.Queries
	Hub     *hub.Hub
}

func (h *Handler) CreateDevice(c *fiber.Ctx) error {
	var req models.CreateDeviceRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(models.ErrorResponse{
			Error: "Invalid request body",
			Code:  fiber.StatusBadRequest,
		})
	}
	if req.DeviceID == "" || req.Name == "" || req.PublicKeySpki == "" {
		return c.Status(fiber.StatusBadRequest).JSON(models.ErrorResponse{
			Error: "device_id, name, and public_key_spki are required",
			Code:  fiber.StatusBadRequest,
		})
	}

	device, err := h.Queries.CreateDevice(c.Context(), database.CreateDeviceParams{
		ID:            ulid.Make().String(),
		DeviceID:      req.DeviceID,
		Name:          req.Name,
		PublicKeySpki: req.PublicKeySpki,
		Location:      req.Location,
	})
	if err != nil {
		return c.Status(fiber.StatusConflict).JSON(models.ErrorResponse{
			Error: "Failed to create device (device_id may already exist)",
			Code:  fiber.StatusConflict,
		})
	}
	return c.Status(fiber.StatusCreated).JSON(toDeviceModel(device, h.Hub.IsOnline(device.ID)))
}

func (h *Handler) ListDevices(c *fiber.Ctx) error {
	devices, err := h.Queries.ListDevices(c.Context())
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(models.ErrorResponse{
			Error: "Failed to list devices",
			Code:  fiber.StatusInternalServerError,
		})
	}
	out := make([]models.Device, len(devices))
	for i, d := range devices {
		out[i] = toDeviceModel(d, h.Hub.IsOnline(d.ID))
	}
	return c.JSON(out)
}

func (h *Handler) GetDevice(c *fiber.Ctx) error {
	id := c.Params("id")
	device, err := h.Queries.GetDeviceByID(c.Context(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return c.Status(fiber.StatusNotFound).JSON(models.ErrorResponse{
				Error: "Device not found",
				Code:  fiber.StatusNotFound,
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(models.ErrorResponse{
			Error: "Failed to get device",
			Code:  fiber.StatusInternalServerError,
		})
	}
	return c.JSON(toDeviceModel(device, h.Hub.IsOnline(device.ID)))
}

func (h *Handler) DeleteDevice(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := h.Queries.GetDeviceByID(c.Context(), id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return c.Status(fiber.StatusNotFound).JSON(models.ErrorResponse{
				Error: "Device not found",
				Code:  fiber.StatusNotFound,
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(models.ErrorResponse{
			Error: "Failed to get device",
			Code:  fiber.StatusInternalServerError,
		})
	}
	if err := h.Queries.DeleteWeatherReadingsByDevice(c.Context(), id); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(models.ErrorResponse{
			Error: "Failed to delete device readings",
			Code:  fiber.StatusInternalServerError,
		})
	}
	_ = h.Queries.DeleteWifiReadingsByDevice(c.Context(), id)
	if err := h.Queries.DeleteDevice(c.Context(), id); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(models.ErrorResponse{
			Error: "Failed to delete device",
			Code:  fiber.StatusInternalServerError,
		})
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *Handler) GetLiveWeather(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := h.Queries.GetDeviceByID(c.Context(), id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return c.Status(fiber.StatusNotFound).JSON(models.ErrorResponse{
				Error: "Device not found",
				Code:  fiber.StatusNotFound,
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(models.ErrorResponse{
			Error: "Failed to get device",
			Code:  fiber.StatusInternalServerError,
		})
	}

	reading, err := h.Queries.GetLiveWeatherByDevice(c.Context(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return c.Status(fiber.StatusNotFound).JSON(models.ErrorResponse{
				Error: "No live reading exists",
				Code:  fiber.StatusNotFound,
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(models.ErrorResponse{
			Error: "Failed to fetch live reading",
			Code:  fiber.StatusInternalServerError,
		})
	}
	return c.JSON(toWeatherReading(reading))
}

func (h *Handler) GetWeatherHistory(c *fiber.Ctx) error {
	id := c.Params("id")
	fromStr := c.Query("from")
	toStr := c.Query("to")
	if fromStr == "" || toStr == "" {
		return c.Status(fiber.StatusBadRequest).JSON(models.ErrorResponse{
			Error: "Must provide both 'from' and 'to' timestamp parameters",
			Code:  fiber.StatusBadRequest,
		})
	}
	from, errFrom := time.Parse(time.RFC3339, fromStr)
	to, errTo := time.Parse(time.RFC3339, toStr)
	if errFrom != nil || errTo != nil {
		return c.Status(fiber.StatusBadRequest).JSON(models.ErrorResponse{
			Error: "Invalid timestamp format, must use RFC3339",
			Code:  fiber.StatusBadRequest,
		})
	}

	if _, err := h.Queries.GetDeviceByID(c.Context(), id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return c.Status(fiber.StatusNotFound).JSON(models.ErrorResponse{
				Error: "Device not found",
				Code:  fiber.StatusNotFound,
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(models.ErrorResponse{
			Error: "Failed to get device",
			Code:  fiber.StatusInternalServerError,
		})
	}

	readings, err := h.Queries.GetWeatherHistoryByDevice(c.Context(), database.GetWeatherHistoryByDeviceParams{
		DeviceID:     id,
		RecordedAt:   pgtype.Timestamptz{Time: from, Valid: true},
		RecordedAt_2: pgtype.Timestamptz{Time: to, Valid: true},
	})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(models.ErrorResponse{
			Error: "Failed to fetch history",
			Code:  fiber.StatusInternalServerError,
		})
	}

	out := make([]models.WeatherReading, len(readings))
	for i, r := range readings {
		out[i] = toWeatherReading(r)
	}
	return c.JSON(out)
}

func (h *Handler) GetWifiHistory(c *fiber.Ctx) error {
	id := c.Params("id")
	fromStr := c.Query("from")
	toStr := c.Query("to")
	if fromStr == "" || toStr == "" {
		return c.Status(fiber.StatusBadRequest).JSON(models.ErrorResponse{
			Error: "Must provide both 'from' and 'to' timestamp parameters",
			Code:  fiber.StatusBadRequest,
		})
	}
	from, errFrom := time.Parse(time.RFC3339, fromStr)
	to, errTo := time.Parse(time.RFC3339, toStr)
	if errFrom != nil || errTo != nil {
		return c.Status(fiber.StatusBadRequest).JSON(models.ErrorResponse{
			Error: "Invalid timestamp format, must use RFC3339",
			Code:  fiber.StatusBadRequest,
		})
	}

	if _, err := h.Queries.GetDeviceByID(c.Context(), id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return c.Status(fiber.StatusNotFound).JSON(models.ErrorResponse{
				Error: "Device not found",
				Code:  fiber.StatusNotFound,
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(models.ErrorResponse{
			Error: "Failed to get device",
			Code:  fiber.StatusInternalServerError,
		})
	}

	readings, err := h.Queries.GetWifiHistoryByDevice(c.Context(), database.GetWifiHistoryByDeviceParams{
		DeviceID:     id,
		RecordedAt:   pgtype.Timestamptz{Time: from, Valid: true},
		RecordedAt_2: pgtype.Timestamptz{Time: to, Valid: true},
	})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(models.ErrorResponse{
			Error: "Failed to fetch wifi history",
			Code:  fiber.StatusInternalServerError,
		})
	}

	out := make([]models.WifiReading, len(readings))
	for i, r := range readings {
		out[i] = toWifiReading(r)
	}
	return c.JSON(out)
}

func (h *Handler) SendCommand(c *fiber.Ctx) error {
	id := c.Params("id")
	var req models.SendCommandRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(models.ErrorResponse{
			Error: "Invalid request body",
			Code:  fiber.StatusBadRequest,
		})
	}
	if req.Name == "" {
		return c.Status(fiber.StatusBadRequest).JSON(models.ErrorResponse{
			Error: "name is required",
			Code:  fiber.StatusBadRequest,
		})
	}
	if !ws.AllowedCommands[req.Name] {
		return c.Status(fiber.StatusBadRequest).JSON(models.ErrorResponse{
			Error: "unknown command",
			Code:  fiber.StatusBadRequest,
		})
	}

	if _, err := h.Queries.GetDeviceByID(c.Context(), id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return c.Status(fiber.StatusNotFound).JSON(models.ErrorResponse{
				Error: "Device not found",
				Code:  fiber.StatusNotFound,
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(models.ErrorResponse{
			Error: "Failed to get device",
			Code:  fiber.StatusInternalServerError,
		})
	}

	cmdID := uuid.NewString()
	frame := ws.CommandFrame{
		Type:    ws.TypeCommand,
		ID:      cmdID,
		Name:    req.Name,
		Payload: req.Payload,
	}
	// Timed from the moment it is written, so the ack carries a real
	// round trip and not the browser's polling latency.
	h.Hub.MarkCommandSent(cmdID)
	if err := h.Hub.SendJSON(id, frame); err != nil {
		h.Hub.DropCommand(cmdID)
		if errors.Is(err, hub.ErrDeviceOffline) {
			return c.Status(fiber.StatusServiceUnavailable).JSON(models.ErrorResponse{
				Error: "Device offline",
				Code:  fiber.StatusServiceUnavailable,
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(models.ErrorResponse{
			Error: "Failed to send command",
			Code:  fiber.StatusInternalServerError,
		})
	}

	return c.Status(fiber.StatusAccepted).JSON(fiber.Map{
		"message":    "command sent",
		"command_id": cmdID,
		"name":       req.Name,
	})
}

func toDeviceModel(d database.Device, online bool) models.Device {
	out := models.Device{
		ID:            d.ID,
		DeviceID:      d.DeviceID,
		Name:          d.Name,
		PublicKeySpki: d.PublicKeySpki,
		Location:      d.Location,
		Status:        d.Status,
		Online:        online,
		CreatedAt:     d.CreatedAt.Time,
	}
	if d.LastSeenAt.Valid {
		t := d.LastSeenAt.Time
		out.LastSeenAt = &t
	}
	if d.WifiRssiDbm.Valid {
		v := int(d.WifiRssiDbm.Int32)
		out.WifiRssiDbm = &v
	}
	if d.RttMs.Valid {
		v := int(d.RttMs.Int32)
		out.RttMs = &v
	}
	if d.FreeHeapKb.Valid {
		v := int(d.FreeHeapKb.Int32)
		out.FreeHeapKb = &v
	}
	if d.UptimeSec.Valid {
		v := int(d.UptimeSec.Int32)
		out.UptimeSec = &v
	}
	if d.Firmware.Valid {
		s := d.Firmware.String
		out.Firmware = &s
	}
	if d.Ip.Valid {
		s := d.Ip.String
		out.IP = &s
	}
	if d.Ssid.Valid {
		s := d.Ssid.String
		out.SSID = &s
	}
	if d.StatusAt.Valid {
		t := d.StatusAt.Time
		out.StatusAt = &t
	}
	return out
}

func toWifiReading(r database.WifiReading) models.WifiReading {
	id := ""
	if r.ID.Valid {
		if u, err := uuid.FromBytes(r.ID.Bytes[:]); err == nil {
			id = u.String()
		}
	}
	return models.WifiReading{
		ID:         id,
		DeviceID:   r.DeviceID,
		RecordedAt: r.RecordedAt.Time,
		RssiDbm:    int(r.RssiDbm),
		SSID:       r.Ssid,
	}
}

func toWeatherReading(r database.WeatherReading) models.WeatherReading {
	id := ""
	if r.ID.Valid {
		if u, err := uuid.FromBytes(r.ID.Bytes[:]); err == nil {
			id = u.String()
		}
	}
	return models.WeatherReading{
		ID:                  id,
		DeviceID:            r.DeviceID,
		RecordedAt:          r.RecordedAt.Time,
		TemperatureC:        r.TemperatureC,
		RelativeHumidityPct: r.RelativeHumidityPct,
		PressureHpa:         r.PressureHpa,
		LightLevel:          int(r.LightLevel),
	}
}
