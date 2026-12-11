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

// Plausibility bounds for the public aggregates. They mirror, unchanged, the
// is_valid predicate in api/sql/query.sql, which is where the real filtering
// happens; the copies here let /current re-check the rows it receives and let
// the rule be unit-tested without a database.
//
// Why they exist: a failed AHT20 read is stored as -50 °C / 0 %RH and a failing
// BMP280 reports ~620 hPa. Those sentinels are real rows (the admin API keeps
// serving them verbatim) but they must never reach a public mean/min/max.
const (
	minTemperatureC = -40.0
	maxTemperatureC = 60.0
	minPressureHpa  = 800.0
	maxPressureHpa  = 1100.0
)

func inTemperatureRange(v float64) bool { return v >= minTemperatureC && v <= maxTemperatureC }

// Humidity is exclusive at 0: the 0 % sentinel of a failed read is not a
// physically meaningful measurement on this hardware.
func inHumidityRange(v float64) bool { return v > 0 && v <= 100 }

func inPressureRange(v float64) bool { return v >= minPressureHpa && v <= maxPressureHpa }

// IsPlausibleReading reports whether one reading may be aggregated for the
// public API. It is the single Go expression of the bounds above.
func IsPlausibleReading(temperatureC, humidityPct, pressureHpa float64) bool {
	return inTemperatureRange(temperatureC) &&
		inHumidityRange(humidityPct) &&
		inPressureRange(pressureHpa)
}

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
// reading. It deliberately carries no station identifier. Samples counts the
// readings that were aggregated and Rejected the implausible ones the SQL
// dropped before aggregating.
type stationBucket struct {
	Start       time.Time
	Temperature stationStat
	Humidity    stationStat
	Pressure    stationStat
	Samples     int
	Rejected    int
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
	// Readings the SQL dropped as implausible, per bucket, including the whole
	// sample count of a station row that is itself implausible.
	rejected := make(map[time.Time]int, len(stations))
	for _, s := range stations {
		if _, seen := grouped[s.Start]; !seen {
			order = append(order, s.Start)
		}
		if !plausibleStationBucket(s) {
			// Backstop: the SQL only aggregates plausible readings, so an
			// implausible summary means a sentinel slipped through. Drop the
			// station from this bucket instead of poisoning the mean.
			rejected[s.Start] += s.Samples + s.Rejected
			continue
		}
		grouped[s.Start] = append(grouped[s.Start], s)
		rejected[s.Start] += s.Rejected
	}
	sort.Slice(order, func(i, j int) bool { return order[i].Before(order[j]) })

	out := make([]models.PublicBucket, 0, len(order))
	for _, start := range order {
		members := grouped[start]
		if len(members) == 0 {
			// Every station in the bucket was implausible: nothing to publish.
			continue
		}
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
			Rejected:    rejected[start],
			Temperature: foldStat(temps),
			Humidity:    foldStat(humidity),
			Pressure:    foldStat(pressure),
		})
	}
	return out
}

// plausibleStationBucket reports whether a stage-one station summary could have
// been built from readings inside the bounds. Valid readings are within the
// bounds, so any station min/max outside them means the summary contains a
// sentinel.
func plausibleStationBucket(s stationBucket) bool {
	return inTemperatureRange(s.Temperature.Min) && inTemperatureRange(s.Temperature.Max) &&
		inHumidityRange(s.Humidity.Min) && inHumidityRange(s.Humidity.Max) &&
		inPressureRange(s.Pressure.Min) && inPressureRange(s.Pressure.Max)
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

// plausibleReadings drops rows carrying an implausible value. GetLatestReadings
// PerActiveDevice already selects each station's newest *valid* reading, so this
// is a backstop against a regression there: a sentinel must never be what
// /current headlines, and a station that only has one is not "reporting".
func plausibleReadings(rows []database.GetLatestReadingsPerActiveDeviceRow) []database.GetLatestReadingsPerActiveDeviceRow {
	out := make([]database.GetLatestReadingsPerActiveDeviceRow, 0, len(rows))
	for _, r := range rows {
		if IsPlausibleReading(r.TemperatureC, r.RelativeHumidityPct, r.PressureHpa) {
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
			Rejected:    int(r.Rejected),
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
			Rejected:    int(r.Rejected),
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
