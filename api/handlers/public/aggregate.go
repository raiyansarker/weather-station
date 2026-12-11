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

// Plausibility bounds for the public aggregates, applied per metric. They mirror
// the is_valid_* predicates in api/sql/query.sql, which is where the real
// filtering happens; the copies here let /current re-check the values it
// receives and let the rule be unit-tested without a database.
//
// Why they exist: a failed AHT20 read is stored as -50 °C / 0 %RH and a failing
// BMP280 reports ~620 hPa. Those are real rows (the admin API keeps serving them
// verbatim) but they must never reach a public aggregate. Each metric is judged
// on its own: a dead barometer must not black out temperature and humidity.
const (
	minTemperatureC = -40.0
	maxTemperatureC = 60.0
	minPressureHpa  = 800.0
	maxPressureHpa  = 1100.0
)

// IsPlausibleTemperature reports whether a temperature may be aggregated.
func IsPlausibleTemperature(v float64) bool { return v >= minTemperatureC && v <= maxTemperatureC }

// IsPlausibleHumidity reports whether a humidity may be aggregated. The bound is
// exclusive at 0: the 0 % sentinel of a failed read is not a physically
// meaningful measurement on this hardware.
func IsPlausibleHumidity(v float64) bool { return v > 0 && v <= 100 }

// IsPlausiblePressure reports whether a pressure may be aggregated.
func IsPlausiblePressure(v float64) bool { return v >= minPressureHpa && v <= maxPressureHpa }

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

// stationMetric is one station's summary of one metric in one bucket. Valid is
// false when the station had no plausible value for that metric, in which case
// Mean/Min/Max are a placeholder and the station contributes nothing to that
// metric's published stats (it is never averaged as a zero).
type stationMetric struct {
	Valid    bool
	Mean     float64
	Min      float64
	Max      float64
	Samples  int
	Rejected int
}

// newStationMetric builds a stage-one metric. sqlc cannot infer NULLness for
// FILTER aggregates, so the query returns a placeholder value plus the sample
// count; a zero count means "no valid reading for this metric" and the
// placeholder is discarded here. inBounds is the backstop for a regression in
// the SQL predicate.
func newStationMetric(mean, min, max float64, samples, rejected int64, inBounds func(float64) bool) stationMetric {
	m := stationMetric{Samples: int(samples), Rejected: int(rejected)}
	if m.Samples == 0 {
		return m
	}
	if !inBounds(min) || !inBounds(max) {
		// The SQL only aggregates plausible values, so this means a sentinel
		// slipped through: count the values as rejected rather than publish them.
		m.Rejected += m.Samples
		m.Samples = 0
		return m
	}
	m.Valid = true
	m.Mean = mean
	m.Min = min
	m.Max = max
	return m
}

// stationBucket is stage one for a whole bucket: one row per station, never per
// reading. It deliberately carries no station identifier, and each metric stands
// on its own so a missing metric never affects the others.
type stationBucket struct {
	Start       time.Time
	Temperature stationMetric
	Humidity    stationMetric
	Pressure    stationMetric
}

// mergeBuckets is stage two of the aggregation. Per bucket and per metric it
// takes the mean of the per-station means, so two stations at different cadences
// weigh equally, while min and max stay the extremes over that metric's valid
// readings. A metric with no contributing station is nil, and a bucket with all
// three metrics nil is dropped. Buckets are returned oldest first.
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
		bucket := models.PublicBucket{
			Start:       start,
			Temperature: foldMetric(members, func(m stationBucket) stationMetric { return m.Temperature }),
			Humidity:    foldMetric(members, func(m stationBucket) stationMetric { return m.Humidity }),
			Pressure:    foldMetric(members, func(m stationBucket) stationMetric { return m.Pressure }),
		}
		if bucket.Temperature == nil && bucket.Humidity == nil && bucket.Pressure == nil {
			// Nothing at all was measurable in this bucket: omit it.
			continue
		}
		out = append(out, bucket)
	}
	return out
}

// foldMetric performs stage two for a single metric inside one bucket: the mean
// of the per-station means, the extremes over their valid readings, and the
// counts. Rejected is summed over every station row in the bucket (including
// rows whose metric is missing), because those readings were dropped for this
// metric too; Samples only counts the readings that were aggregated. Nil is
// returned when no station has a valid value for the metric.
func foldMetric(members []stationBucket, pick func(stationBucket) stationMetric) *models.PublicBucketStat {
	contributors := make([]stationMetric, 0, len(members))
	rejected := 0
	for _, member := range members {
		m := pick(member)
		rejected += m.Rejected
		if m.Valid {
			contributors = append(contributors, m)
		}
	}
	if len(contributors) == 0 {
		return nil
	}
	means := make([]float64, len(contributors))
	lo, hi := contributors[0].Min, contributors[0].Max
	samples := 0
	for i, m := range contributors {
		means[i] = m.Mean
		samples += m.Samples
		if m.Min < lo {
			lo = m.Min
		}
		if m.Max > hi {
			hi = m.Max
		}
	}
	return &models.PublicBucketStat{
		Mean:     round1(mean(means)),
		Min:      round1(lo),
		Max:      round1(hi),
		Stations: len(contributors),
		Samples:  samples,
		Rejected: rejected,
	}
}

// metricReading is one station's live value for one metric, with the timestamp
// of the reading it came from. Valid is false when the station has no usable
// value for that metric, which is independent of the other two metrics.
type metricReading struct {
	Valid      bool
	Value      float64
	RecordedAt time.Time
}

// latestReading is one station's live values, per metric.
type latestReading struct {
	Temperature metricReading
	Humidity    metricReading
	Pressure    metricReading
}

// latestReadings converts the SQL rows. Each metric's validity comes from its own
// timestamp, which is the NULL-safe signal in the row (sqlc types the value
// columns as NOT NULL, see the query comment).
func latestReadings(rows []database.GetLatestReadingsPerActiveDeviceRow) []latestReading {
	out := make([]latestReading, len(rows))
	for i, r := range rows {
		out[i] = latestReading{
			Temperature: metricReading{
				Valid:      r.TemperatureRecordedAt.Valid,
				Value:      r.TemperatureC,
				RecordedAt: r.TemperatureRecordedAt.Time,
			},
			Humidity: metricReading{
				Valid:      r.HumidityRecordedAt.Valid,
				Value:      r.RelativeHumidityPct,
				RecordedAt: r.HumidityRecordedAt.Time,
			},
			Pressure: metricReading{
				Valid:      r.PressureRecordedAt.Valid,
				Value:      r.PressureHpa,
				RecordedAt: r.PressureRecordedAt.Time,
			},
		}
	}
	return out
}

// liveWindow blanks the metrics whose own reading fell outside the live window.
// The query bounds each probe with the same cutoff; this keeps the rule explicit
// (and testable) instead of implicit in SQL.
func (r latestReading) liveWindow(cutoff time.Time) latestReading {
	return latestReading{
		Temperature: windowed(r.Temperature, cutoff),
		Humidity:    windowed(r.Humidity, cutoff),
		Pressure:    windowed(r.Pressure, cutoff),
	}
}

func windowed(m metricReading, cutoff time.Time) metricReading {
	if !m.Valid || m.RecordedAt.Before(cutoff) {
		return metricReading{}
	}
	return m
}

// plausible blanks the metrics whose value is outside its bounds. The query only
// selects plausible values; this is a backstop against a regression there.
func (r latestReading) plausible() latestReading {
	return latestReading{
		Temperature: bounded(r.Temperature, IsPlausibleTemperature),
		Humidity:    bounded(r.Humidity, IsPlausibleHumidity),
		Pressure:    bounded(r.Pressure, IsPlausiblePressure),
	}
}

func bounded(m metricReading, inBounds func(float64) bool) metricReading {
	if !m.Valid || !inBounds(m.Value) {
		return metricReading{}
	}
	return m
}

// anyValid reports whether the station has any usable metric at all.
func (r latestReading) anyValid() bool {
	return r.Temperature.Valid || r.Humidity.Valid || r.Pressure.Valid
}

// newest is the latest timestamp among the valid metrics.
func (r latestReading) newest() (time.Time, bool) {
	var newest time.Time
	found := false
	for _, m := range []metricReading{r.Temperature, r.Humidity, r.Pressure} {
		if !m.Valid {
			continue
		}
		if !found || m.RecordedAt.After(newest) {
			newest = m.RecordedAt
			found = true
		}
	}
	return newest, found
}

// aggregateMetric summarises one metric across the stations that contributed it.
// Nil when nobody did, which the response publishes as an explicit null.
func aggregateMetric(readings []latestReading, pick func(latestReading) metricReading) *models.PublicMetricStat {
	values := make([]float64, 0, len(readings))
	lo, hi := 0.0, 0.0
	for _, r := range readings {
		m := pick(r)
		if !m.Valid {
			continue
		}
		if len(values) == 0 || m.Value < lo {
			lo = m.Value
		}
		if len(values) == 0 || m.Value > hi {
			hi = m.Value
		}
		values = append(values, m.Value)
	}
	if len(values) == 0 {
		return nil
	}
	return &models.PublicMetricStat{
		Mean:     round1(mean(values)),
		Min:      round1(lo),
		Max:      round1(hi),
		Stations: len(values),
	}
}

// toStationBucketsFromHourly converts stage-one SQL rows into the pure input of
// mergeBuckets.
func toStationBucketsFromHourly(rows []database.GetHourlyStationSummariesRow) []stationBucket {
	out := make([]stationBucket, len(rows))
	for i, r := range rows {
		out[i] = stationBucket{
			Start:       r.BucketStart.Time,
			Temperature: newStationMetric(r.TemperatureMean, r.TemperatureMin, r.TemperatureMax, r.TemperatureSamples, r.TemperatureRejected, IsPlausibleTemperature),
			Humidity:    newStationMetric(r.HumidityMean, r.HumidityMin, r.HumidityMax, r.HumiditySamples, r.HumidityRejected, IsPlausibleHumidity),
			Pressure:    newStationMetric(r.PressureMean, r.PressureMin, r.PressureMax, r.PressureSamples, r.PressureRejected, IsPlausiblePressure),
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
			Temperature: newStationMetric(r.TemperatureMean, r.TemperatureMin, r.TemperatureMax, r.TemperatureSamples, r.TemperatureRejected, IsPlausibleTemperature),
			Humidity:    newStationMetric(r.HumidityMean, r.HumidityMin, r.HumidityMax, r.HumiditySamples, r.HumidityRejected, IsPlausibleHumidity),
			Pressure:    newStationMetric(r.PressureMean, r.PressureMin, r.PressureMax, r.PressureSamples, r.PressureRejected, IsPlausiblePressure),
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
