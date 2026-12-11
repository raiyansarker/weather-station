package public

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/raiyan/weather-station/api/database"
	"github.com/raiyan/weather-station/api/models"
)

// Supported ?range= values and the resolutions they map to.
const (
	RangeDay   = "day"
	RangeWeek  = "week"
	RangeMonth = "month"

	ResolutionHourly = "hourly"
	ResolutionDaily  = "daily"
)

// window is a resolved ?range= request: the half-open [From, To) span to query
// and the bucket size to aggregate it into.
type window struct {
	Range      string
	Resolution string
	From       time.Time
	To         time.Time
}

// parseRange validates a ?range= query value. An empty value defaults to week.
func parseRange(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", RangeWeek:
		return RangeWeek, true
	case RangeDay:
		return RangeDay, true
	case RangeMonth:
		return RangeMonth, true
	}
	return "", false
}

// bucketWindow turns a range key into query bounds and a resolution. The bounds
// are instants; the bucket edges themselves are cut in STATION_TZ inside SQL.
func bucketWindow(rng string, now time.Time) window {
	switch rng {
	case RangeDay:
		return window{Range: RangeDay, Resolution: ResolutionHourly, From: now.Add(-24 * time.Hour), To: now}
	case RangeMonth:
		return window{Range: RangeMonth, Resolution: ResolutionDaily, From: now.AddDate(0, 0, -30), To: now}
	default:
		return window{Range: RangeWeek, Resolution: ResolutionDaily, From: now.AddDate(0, 0, -7), To: now}
	}
}

// stationStat is one station's summary of one metric in one bucket. It is stage
// one of the two-stage mean and comes straight out of SQL, which is the only
// place that sees individual readings in bulk.
type stationStat struct {
	Mean float64
	Min  float64
	Max  float64
}

// stationBucket is stage one for a whole bucket: one row per station, never per
// reading. It deliberately carries no station identifier.
type stationBucket struct {
	Start       time.Time
	Temperature stationStat
	Humidity    stationStat
	Pressure    stationStat
	Samples     int
}

// aggregateStat summarises one value per station into a single point. Callers
// must pass per-station values, never raw rows: that is what keeps a fast
// sampler from dominating the mean.
func aggregateStat(values []float64) models.PublicStat {
	if len(values) == 0 {
		return models.PublicStat{}
	}
	lo, hi := values[0], values[0]
	for _, v := range values {
		if v < lo {
			lo = v
		}
		if v > hi {
			hi = v
		}
	}
	return models.PublicStat{Mean: round1(mean(values)), Min: round1(lo), Max: round1(hi)}
}

// mergeBuckets is stage two of the aggregation. Per bucket it takes the mean of
// the per-station means, so two stations at different cadences weigh equally,
// while min and max stay the extremes over the bucket's raw readings and
// samples stays the raw reading count. Buckets are returned oldest first.
func mergeBuckets(stations []stationBucket) []models.PublicBucket {
	order := make([]time.Time, 0, len(stations))
	grouped := make(map[time.Time][]stationBucket, len(stations))
	for _, s := range stations {
		if _, seen := grouped[s.Start]; !seen {
			order = append(order, s.Start)
		}
		grouped[s.Start] = append(grouped[s.Start], s)
	}
	sort.Slice(order, func(i, j int) bool { return order[i].Before(order[j]) })

	out := make([]models.PublicBucket, 0, len(order))
	for _, start := range order {
		members := grouped[start]
		temps := make([]stationStat, len(members))
		humidity := make([]stationStat, len(members))
		pressure := make([]stationStat, len(members))
		samples := 0
		for i, m := range members {
			temps[i] = m.Temperature
			humidity[i] = m.Humidity
			pressure[i] = m.Pressure
			samples += m.Samples
		}
		out = append(out, models.PublicBucket{
			Start:       start,
			Stations:    len(members),
			Samples:     samples,
			Temperature: foldStat(temps),
			Humidity:    foldStat(humidity),
			Pressure:    foldStat(pressure),
		})
	}
	return out
}

// foldStat performs stage two for a single metric inside one bucket: the mean of
// the per-station means, and the extremes over every station's raw extremes.
func foldStat(members []stationStat) models.PublicBucketStat {
	if len(members) == 0 {
		return models.PublicBucketStat{}
	}
	means := make([]float64, len(members))
	lo, hi := members[0].Min, members[0].Max
	for i, m := range members {
		means[i] = m.Mean
		if m.Min < lo {
			lo = m.Min
		}
		if m.Max > hi {
			hi = m.Max
		}
	}
	return models.PublicBucketStat{Mean: round1(mean(means)), Min: round1(lo), Max: round1(hi)}
}

// filterLive keeps the stations whose own newest reading is inside the live
// window. The query bounds the scan with the same cutoff; this keeps the rule
// explicit (and testable) instead of implicit in SQL.
func filterLive(rows []database.GetLatestReadingsPerActiveDeviceRow, cutoff time.Time) []database.GetLatestReadingsPerActiveDeviceRow {
	out := make([]database.GetLatestReadingsPerActiveDeviceRow, 0, len(rows))
	for _, r := range rows {
		if !r.RecordedAt.Valid {
			continue
		}
		if !r.RecordedAt.Time.Before(cutoff) {
			out = append(out, r)
		}
	}
	return out
}

// newestReading is the most recent recorded_at among the rows, if any.
func newestReading(rows []database.GetLatestReadingsPerActiveDeviceRow) *time.Time {
	var newest *time.Time
	for _, r := range rows {
		if !r.RecordedAt.Valid {
			continue
		}
		t := r.RecordedAt.Time
		if newest == nil || t.After(*newest) {
			newest = &t
		}
	}
	return newest
}

// toStationBucketsFromHourly converts stage-one SQL rows into the pure input of
// mergeBuckets.
func toStationBucketsFromHourly(rows []database.GetHourlyStationSummariesRow) []stationBucket {
	out := make([]stationBucket, len(rows))
	for i, r := range rows {
		out[i] = stationBucket{
			Start:       r.BucketStart.Time,
			Temperature: stationStat{Mean: r.TemperatureMean, Min: r.TemperatureMin, Max: r.TemperatureMax},
			Humidity:    stationStat{Mean: r.HumidityMean, Min: r.HumidityMin, Max: r.HumidityMax},
			Pressure:    stationStat{Mean: r.PressureMean, Min: r.PressureMin, Max: r.PressureMax},
			Samples:     int(r.Samples),
		}
	}
	return out
}

// toStationBucketsFromDaily is toStationBucketsFromHourly for local-day buckets.
func toStationBucketsFromDaily(rows []database.GetDailyStationSummariesRow) []stationBucket {
	out := make([]stationBucket, len(rows))
	for i, r := range rows {
		out[i] = stationBucket{
			Start:       r.BucketStart.Time,
			Temperature: stationStat{Mean: r.TemperatureMean, Min: r.TemperatureMin, Max: r.TemperatureMax},
			Humidity:    stationStat{Mean: r.HumidityMean, Min: r.HumidityMin, Max: r.HumidityMax},
			Pressure:    stationStat{Mean: r.PressureMean, Min: r.PressureMin, Max: r.PressureMax},
			Samples:     int(r.Samples),
		}
	}
	return out
}

func mean(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

// round1 trims float noise to one decimal place, which is the resolution the
// public payloads publish.
func round1(v float64) float64 {
	return math.Round(v*10) / 10
}
