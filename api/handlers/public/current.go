package public

import (
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/raiyan/weather-station/api/models"
)

// GetCurrent reports the network's live conditions, judged per metric.
//
// Each metric is summarised across the stations that currently have a valid
// value *for that metric*: temperature, humidity and pressure can each come from
// a different set of stations and a different timestamp. A metric nobody can
// measure right now is an explicit JSON null rather than an omitted key or a
// zero, and a station with a dead barometer still counts for temperature and
// humidity.
//
//	200 snapshot (stale=true when no metric has any live value)
//	304 If-None-Match matched
//	400 STATION_TZ is not a resolvable zone
//	503 no active stations, or no reading has ever been stored
func (h *Handler) GetCurrent(c *fiber.Ctx) error {
	if _, err := h.location(); err != nil {
		return h.badRequest(c, "Invalid timezone configuration")
	}

	now := h.clock()
	if body, etag, ok := h.Cache.Get(cacheKeyCurrent, now); ok {
		return h.serve(c, body, etag)
	}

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
	// The query already picks each metric's newest plausible value inside the
	// window; re-apply both rules per metric so a regression there cannot leak a
	// sentinel or a stale value into the aggregate.
	readings := make([]latestReading, 0, len(rows))
	for _, reading := range latestReadings(rows) {
		reading = reading.plausible().liveWindow(cutoff)
		if reading.anyValid() {
			readings = append(readings, reading)
		}
	}

	resp := models.PublicCurrentResponse{
		Network:     h.network(int(stations), len(readings)),
		Stale:       len(readings) == 0,
		GeneratedAt: now.UTC(),
		Current: models.PublicCurrent{
			TemperatureC:        aggregateMetric(readings, func(r latestReading) metricReading { return r.Temperature }),
			RelativeHumidityPct: aggregateMetric(readings, func(r latestReading) metricReading { return r.Humidity }),
			PressureHpa:         aggregateMetric(readings, func(r latestReading) metricReading { return r.Pressure }),
		},
	}
	if observingSince.Valid {
		t := observingSince.Time.UTC()
		resp.ObservingSince = &t
	}
	if newest, ok := newestReading(readings); ok {
		t := newest.UTC()
		resp.Current.RecordedAt = &t
	}

	return h.writeJSON(c, cacheKeyCurrent, etagFor("current", "", resp.Current.RecordedAt), now, resp)
}

// newestReading is the newest timestamp among the metrics that actually
// contributed, which is what the ETag and current.recorded_at are derived from.
func newestReading(readings []latestReading) (time.Time, bool) {
	var newest time.Time
	found := false
	for _, r := range readings {
		t, ok := r.newest()
		if !ok {
			continue
		}
		if !found || t.After(newest) {
			newest = t
			found = true
		}
	}
	return newest, found
}
