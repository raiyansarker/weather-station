package public

import (
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/raiyan/weather-station/api/database"
	"github.com/raiyan/weather-station/api/models"
)

// GetReadings aggregates the network's history into buckets cut on the
// STATION_TZ wall clock: ?range=day gives 24 hourly buckets, week 7 local days,
// month 30 local days (week is the default).
//
// Aggregation is per metric. For each metric in a bucket the mean is the mean of
// the per-station means (a station counts once however often it samples), min/max
// are the extremes over that metric's valid readings, samples counts those
// readings, rejected counts the ones dropped for that metric alone, and stations
// counts the stations that contributed it. A metric with no valid reading is an
// explicit null; the bucket is omitted only when all three are null.
//
//	200 buckets
//	304 If-None-Match matched
//	400 invalid range, or STATION_TZ is not a resolvable zone
//	503 no active stations, or no reading has ever been stored
func (h *Handler) GetReadings(c *fiber.Ctx) error {
	loc, err := h.location()
	if err != nil {
		return h.badRequest(c, "Invalid timezone configuration")
	}
	rng, ok := parseRange(c.Query("range"))
	if !ok {
		return h.badRequest(c, "Invalid range: use day, week or month")
	}

	now := h.clock()
	cacheKey := cacheKeyReadings(rng)
	if body, etag, cached := h.Cache.Get(cacheKey, now); cached {
		return h.serve(c, body, etag)
	}

	stations, err := h.Queries.CountActiveDevices(c.Context())
	if err != nil {
		return h.internalError(c, "Failed to count stations")
	}
	if stations == 0 {
		return h.unavailable(c, "No active stations")
	}

	win := bucketWindow(rng, now)
	params := database.GetNewestReadingInWindowParams{
		FromTime: pgtype.Timestamptz{Time: win.From, Valid: true},
		ToTime:   pgtype.Timestamptz{Time: win.To, Valid: true},
	}

	var summaries []stationBucket
	if win.Resolution == ResolutionHourly {
		rows, err := h.Queries.GetHourlyStationSummaries(c.Context(), database.GetHourlyStationSummariesParams{
			Tz:       h.StationTZ,
			FromTime: params.FromTime,
			ToTime:   params.ToTime,
		})
		if err != nil {
			return h.internalError(c, "Failed to aggregate hourly readings")
		}
		summaries = toStationBucketsFromHourly(rows)
	} else {
		rows, err := h.Queries.GetDailyStationSummaries(c.Context(), database.GetDailyStationSummariesParams{
			Tz:       h.StationTZ,
			FromTime: params.FromTime,
			ToTime:   params.ToTime,
		})
		if err != nil {
			return h.internalError(c, "Failed to aggregate daily readings")
		}
		summaries = toStationBucketsFromDaily(rows)
	}

	buckets := mergeBuckets(summaries)
	if len(buckets) == 0 {
		// Nothing in the window is only an error while nothing exists at all.
		observingSince, err := h.Queries.GetObservingSince(c.Context())
		if err != nil {
			return h.internalError(c, "Failed to read observation history")
		}
		if !observingSince.Valid {
			return h.unavailable(c, "No weather readings yet")
		}
	}
	// Bucket edges denote local time, so report them with the station offset.
	for i := range buckets {
		buckets[i].Start = buckets[i].Start.In(loc)
	}

	newestRow, err := h.Queries.GetNewestReadingInWindow(c.Context(), params)
	if err != nil {
		return h.internalError(c, "Failed to read latest observation")
	}
	var newest *time.Time
	if newestRow.Valid {
		t := newestRow.Time
		newest = &t
	}

	resp := models.PublicReadingsResponse{
		Range:       rng,
		Resolution:  win.Resolution,
		Timezone:    h.StationTZ,
		From:        win.From.UTC(),
		To:          win.To.UTC(),
		GeneratedAt: now.UTC(),
		Buckets:     buckets,
	}
	return h.writeJSON(c, cacheKey, etagFor("readings", rng, newest), now, resp)
}
