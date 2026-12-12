// Package public serves the unauthenticated, network-aggregated weather API
// under /api/v1/public. Every response is aggregated across all devices with
// status = 'active', so nothing device-identifying (id, name, ip, ssid, key)
// can leak through these handlers.
package public

import (
	"encoding/json"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/raiyan/weather-station/api/config"
	"github.com/raiyan/weather-station/api/database"
	"github.com/raiyan/weather-station/api/models"
)

// Fixed network metadata reported with every payload. The network has a single
// deployment-wide identity, so these are constants rather than device facts.
const (
	networkName    = "Weather Station Network"
	cadenceMinutes = 60
	// cacheControlValue keeps viewers off stale copies: no-store would forbid
	// even a conditional GET, while no-cache forces a revalidation every time,
	// so a reader always gets what the database holds right now and pays only
	// for a 304 when nothing has landed since. Nothing is cached server-side.
	cacheControlValue = "no-cache"
)

// networkSensors lists the fitted sensor models. Copied into responses so a
// caller cannot mutate package state.
var networkSensors = []string{"AHT20", "BMP280"}

// Handler serves public HTTP endpoints. Like the admin handler it is a thin
// struct over the sqlc queries; unlike the admin handler it never sees or
// returns a device identifier.
type Handler struct {
	Queries *database.Queries

	// StationTZ is the IANA zone daily/monthly buckets are cut in and that is
	// echoed to clients.
	StationTZ string
	// LiveWindow is how old a station's newest reading may be to count as
	// reporting in /current.
	LiveWindow time.Duration
	// Now is overridable in tests; nil means time.Now.
	Now func() time.Time
}

// NewHandler builds the public handler, filling unset tunables with defaults.
func NewHandler(queries *database.Queries, cfg config.PublicConfig) *Handler {
	h := &Handler{
		Queries:    queries,
		StationTZ:  cfg.StationTZ,
		LiveWindow: cfg.LiveWindow,
	}
	if h.StationTZ == "" {
		h.StationTZ = config.DefaultStationTZ
	}
	if h.LiveWindow <= 0 {
		h.LiveWindow = config.DefaultLiveWindow
	}
	return h
}

func (h *Handler) clock() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now()
}

// location resolves the configured station time zone.
func (h *Handler) location() (*time.Location, error) {
	return time.LoadLocation(h.StationTZ)
}

// serve writes a payload with the revalidation headers: an ETag, no-cache so a
// viewer asks again, and 304 when the caller already has this representation.
func (h *Handler) serve(c *fiber.Ctx, body []byte, etag string) error {
	c.Set(fiber.HeaderCacheControl, cacheControlValue)
	c.Set(fiber.HeaderETag, etag)
	c.Set(fiber.HeaderVary, fiber.HeaderAcceptEncoding)
	if IfNoneMatchMatches(c.Get(fiber.HeaderIfNoneMatch), etag) {
		// RFC 9110: a 304 carries no body, only the validators.
		c.Status(fiber.StatusNotModified)
		return nil
	}
	c.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
	return c.Send(body)
}

// network builds the fixed network block for a response.
func (h *Handler) network(stations, reporting int) models.PublicNetwork {
	return models.PublicNetwork{
		Name:              networkName,
		Stations:          stations,
		StationsReporting: reporting,
		Sensors:           append([]string(nil), networkSensors...),
		CadenceMinutes:    cadenceMinutes,
		Timezone:          h.StationTZ,
	}
}

func (h *Handler) badRequest(c *fiber.Ctx, msg string) error {
	return c.Status(fiber.StatusBadRequest).JSON(models.ErrorResponse{
		Error: msg,
		Code:  fiber.StatusBadRequest,
	})
}

func (h *Handler) unavailable(c *fiber.Ctx, msg string) error {
	return c.Status(fiber.StatusServiceUnavailable).JSON(models.ErrorResponse{
		Error: msg,
		Code:  fiber.StatusServiceUnavailable,
	})
}

func (h *Handler) internalError(c *fiber.Ctx, msg string) error {
	return c.Status(fiber.StatusInternalServerError).JSON(models.ErrorResponse{
		Error: msg,
		Code:  fiber.StatusInternalServerError,
	})
}

// writeJSON marshals and serves a freshly built payload. Every request reads the
// database; there is no in-process copy to go stale.
func (h *Handler) writeJSON(c *fiber.Ctx, etag string, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return h.internalError(c, "Failed to encode response")
	}
	return h.serve(c, body, etag)
}
