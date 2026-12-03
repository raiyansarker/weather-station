package admin

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/raiyan/weather-station/api/database"
	"github.com/raiyan/weather-station/api/models"
)

func (h *Handler) ListLogs(c *fiber.Ctx) error {
	limit := int32(25)
	if v := c.Query("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 500 {
			return c.Status(fiber.StatusBadRequest).JSON(models.ErrorResponse{
				Error: "limit must be between 1 and 500",
				Code:  fiber.StatusBadRequest,
			})
		}
		limit = int32(n)
	}
	offset := int32(0)
	if v := c.Query("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return c.Status(fiber.StatusBadRequest).JSON(models.ErrorResponse{
				Error: "offset must be >= 0",
				Code:  fiber.StatusBadRequest,
			})
		}
		offset = int32(n)
	}

	listParams := database.ListDeviceLogsParams{
		LimitCount:  limit,
		OffsetCount: offset,
	}
	countParams := database.CountDeviceLogsParams{}

	if v := c.Query("device_id"); v != "" {
		listParams.DeviceID = pgtype.Text{String: v, Valid: true}
		countParams.DeviceID = listParams.DeviceID
	}
	if v := c.Query("level"); v != "" {
		listParams.Level = pgtype.Text{String: v, Valid: true}
		countParams.Level = listParams.Level
	}
	if v := c.Query("source"); v != "" {
		listParams.Source = pgtype.Text{String: v, Valid: true}
		countParams.Source = listParams.Source
	}
	if v := strings.TrimSpace(c.Query("q")); v != "" {
		listParams.Q = pgtype.Text{String: v, Valid: true}
		countParams.Q = listParams.Q
	}

	total, err := h.Queries.CountDeviceLogs(c.Context(), countParams)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(models.ErrorResponse{
			Error: "Failed to count logs",
			Code:  fiber.StatusInternalServerError,
		})
	}

	rows, err := h.Queries.ListDeviceLogs(c.Context(), listParams)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(models.ErrorResponse{
			Error: "Failed to list logs",
			Code:  fiber.StatusInternalServerError,
		})
	}

	items := make([]models.DeviceLog, len(rows))
	for i, r := range rows {
		items[i] = toDeviceLog(r)
	}
	return c.JSON(models.DeviceLogList{
		Items: items,
		Total: total,
	})
}

func toDeviceLog(r database.DeviceLog) models.DeviceLog {
	id := ""
	if r.ID.Valid {
		if u, err := uuid.FromBytes(r.ID.Bytes[:]); err == nil {
			id = u.String()
		}
	}
	fields := json.RawMessage(`{}`)
	if len(r.Fields) > 0 {
		fields = json.RawMessage(r.Fields)
	}
	deviceID := ""
	if r.DeviceID.Valid {
		deviceID = r.DeviceID.String
	}
	return models.DeviceLog{
		ID:         id,
		DeviceID:   deviceID,
		RecordedAt: r.RecordedAt.Time,
		Level:      r.Level,
		Source:     r.Source,
		Message:    r.Message,
		Fields:     fields,
	}
}
