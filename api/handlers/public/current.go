package public

import (
	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/raiyan/weather-station/api/models"
)

// GetCurrent reports the network's live conditions.
//
// Each active station contributes exactly one value: its own newest reading,
// kept only when it landed inside PUBLIC_LIVE_WINDOW. The published mean/min/max
// are computed across those per-station values, never across raw rows, so a
// station reporting every minute cannot outvote one reporting hourly.
//
//	200 snapshot (stale=true when no station is inside the live window)
//	304 If-None-Match matched
//	400 STATION_TZ is not a resolvable zone
//	503 no active stations, or no reading has ever been stored
func (h *Handler) GetCurrent(c *fiber.Ctx) error {
	if _, err := h.location(); err != nil {
		return h.badRequest(c, "Invalid timezone configuration")
	}

	// Always a fresh read: the point of this endpoint is the newest reading, and
	// a cached copy can only ever be older than the database.
	now := h.clock()
	stations, err := h.Queries.CountActiveDevices(c.Context())
	if err != nil {
		return h.internalError(c, "Failed to count stations")
	}
	if stations == 0 {
		return h.unavailable(c, "No active stations")
	}

	// observing_since doubles as the "has anything ever been recorded" probe:
	// it is NULL exactly when weather_readings is empty.
	observingSince, err := h.Queries.GetObservingSince(c.Context())
	if err != nil {
		return h.internalError(c, "Failed to read observation history")
	}
	if !observingSince.Valid {
		return h.unavailable(c, "No weather readings yet")
	}

	cutoff := now.Add(-h.LiveWindow)
	rows, err := h.Queries.GetLatestReadingsPerActiveDevice(c.Context(), pgtype.Timestamptz{Time: cutoff, Valid: true})
	if err != nil {
		return h.internalError(c, "Failed to read latest observations")
	}
	// The query already returns each station's newest *plausible* reading; drop
	// anything implausible anyway so a sentinel can never reach the aggregates
	// and a station with only a sentinel is not counted as reporting.
	rows = plausibleReadings(filterLive(rows, cutoff))

	resp := models.PublicCurrentResponse{
		Network:     h.network(int(stations), len(rows)),
		Current:     models.PublicCurrent{Stations: len(rows)},
		Stale:       len(rows) == 0,
		GeneratedAt: now.UTC(),
	}
	if observingSince.Valid {
		t := observingSince.Time.UTC()
		resp.ObservingSince = &t
	}

	newest := newestReading(rows)
	if newest != nil {
		temps := make([]float64, len(rows))
		humidities := make([]float64, len(rows))
		pressures := make([]float64, len(rows))
		for i, r := range rows {
			temps[i] = r.TemperatureC
			humidities[i] = r.RelativeHumidityPct
			pressures[i] = r.PressureHpa
		}
		temperature := aggregateStat(temps)
		humidity := aggregateStat(humidities)
		pressure := aggregateStat(pressures)
		recordedAt := newest.UTC()
		resp.Current.RecordedAt = &recordedAt
		resp.Current.TemperatureC = &temperature
		resp.Current.RelativeHumidityPct = &humidity
		resp.Current.PressureHpa = &pressure
	}

	return h.writeJSON(c, etagFor("current", "", newest), resp)
}
