package public

import (
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/raiyan/weather-station/api/database"
)

func TestParseRange(t *testing.T) {
	cases := []struct {
		name  string
		raw   string
		want  string
		valid bool
	}{
		{"empty defaults to week", "", RangeWeek, true},
		{"week", "week", RangeWeek, true},
		{"day", "day", RangeDay, true},
		{"month", "month", RangeMonth, true},
		{"trimmed and case folded", "  MONTH ", RangeMonth, true},
		{"unknown key", "year", "", false},
		{"numeric", "7", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parseRange(tc.raw)
			if ok != tc.valid {
				t.Fatalf("parseRange(%q) valid = %v, want %v", tc.raw, ok, tc.valid)
			}
			if got != tc.want {
				t.Fatalf("parseRange(%q) = %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}

func TestBucketWindow(t *testing.T) {
	now := time.Date(2026, 10, 10, 12, 30, 0, 0, time.UTC)
	cases := []struct {
		key        string
		resolution string
		from       time.Time
	}{
		{RangeDay, ResolutionHourly, now.Add(-24 * time.Hour)},
		{RangeWeek, ResolutionDaily, now.AddDate(0, 0, -7)},
		{RangeMonth, ResolutionDaily, now.AddDate(0, 0, -30)},
	}
	for _, tc := range cases {
		t.Run(tc.key, func(t *testing.T) {
			got := bucketWindow(tc.key, now)
			if got.Range != tc.key {
				t.Errorf("Range = %q, want %q", got.Range, tc.key)
			}
			if got.Resolution != tc.resolution {
				t.Errorf("Resolution = %q, want %q", got.Resolution, tc.resolution)
			}
			if !got.From.Equal(tc.from) || !got.To.Equal(now) {
				t.Errorf("window = [%s, %s), want [%s, %s)", got.From, got.To, tc.from, now)
			}
		})
	}
}

// TestMetricBounds pins the three independent predicates, including their edges,
// which is what keeps a dead sensor from invalidating the other two.
func TestMetricBounds(t *testing.T) {
	cases := []struct {
		name  string
		check func(float64) bool
		value float64
		want  bool
	}{
		{"temperature ordinary", IsPlausibleTemperature, 28.2, true},
		{"temperature AHT20 failure", IsPlausibleTemperature, -50, false},
		{"temperature floor", IsPlausibleTemperature, -40, true},
		{"temperature below floor", IsPlausibleTemperature, -40.1, false},
		{"temperature ceiling", IsPlausibleTemperature, 60, true},
		{"temperature above ceiling", IsPlausibleTemperature, 60.1, false},

		{"humidity ordinary", IsPlausibleHumidity, 66, true},
		{"humidity 0 % sentinel", IsPlausibleHumidity, 0, false},
		{"humidity just above zero", IsPlausibleHumidity, 0.1, true},
		{"humidity saturated", IsPlausibleHumidity, 100, true},
		{"humidity above saturation", IsPlausibleHumidity, 100.1, false},

		{"pressure ordinary", IsPlausiblePressure, 1010.8, true},
		{"pressure broken BMP280", IsPlausiblePressure, 619.8, false},
		{"pressure floor", IsPlausiblePressure, 800, true},
		{"pressure below floor", IsPlausiblePressure, 799.9, false},
		{"pressure ceiling", IsPlausiblePressure, 1100, true},
		{"pressure above ceiling", IsPlausiblePressure, 1100.1, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.check(tc.value); got != tc.want {
				t.Fatalf("%s(%v) = %v, want %v", tc.name, tc.value, got, tc.want)
			}
		})
	}
}

func validMetric(meanValue, minValue, maxValue float64, samples int) stationMetric {
	return stationMetric{Valid: true, Mean: meanValue, Min: minValue, Max: maxValue, Samples: samples}
}

func missingMetric(rejected int) stationMetric {
	return stationMetric{Rejected: rejected}
}

func TestNewStationMetric(t *testing.T) {
	t.Run("no valid readings means no metric", func(t *testing.T) {
		got := newStationMetric(0, 0, 0, 0, 4, IsPlausiblePressure)
		if got.Valid || got.Samples != 0 || got.Rejected != 4 {
			t.Fatalf("metric = %+v, want invalid with 4 rejected", got)
		}
	})

	t.Run("plausible values are kept", func(t *testing.T) {
		got := newStationMetric(28, 20, 34, 70, 2, IsPlausibleTemperature)
		if !got.Valid || got.Mean != 28 || got.Min != 20 || got.Max != 34 || got.Samples != 70 || got.Rejected != 2 {
			t.Fatalf("metric = %+v, want valid 28/20/34 with 70 samples and 2 rejected", got)
		}
	})

	t.Run("implausible summary is demoted to rejected", func(t *testing.T) {
		got := newStationMetric(844.6, 619.8, 1014.2, 40, 0, IsPlausiblePressure)
		if got.Valid || got.Samples != 0 || got.Rejected != 40 {
			t.Fatalf("metric = %+v, want invalid with 40 rejected", got)
		}
	})
}

// TestMergeBucketsWeightsStationsEqually is the two-stage rule: with one station
// sampling every 20 minutes (72 samples, mean 20) and one sampling hourly (24
// samples, mean 30), the bucket mean must be 25 — the mean of the two station
// means — not 22.5, which averaging raw rows would give.
func TestMergeBucketsWeightsStationsEqually(t *testing.T) {
	start := time.Date(2026, 10, 9, 18, 0, 0, 0, time.UTC)
	got := mergeBuckets([]stationBucket{
		{
			Start:       start,
			Temperature: validMetric(20, 18, 22, 72),
			Humidity:    validMetric(60, 55, 65, 72),
			Pressure:    validMetric(1010, 1009, 1011, 72),
		},
		{
			Start:       start,
			Temperature: validMetric(30, 26, 34, 24),
			Humidity:    validMetric(80, 70, 90, 24),
			Pressure:    validMetric(1012, 1011, 1013, 24),
		},
	})

	if len(got) != 1 {
		t.Fatalf("buckets = %d, want 1", len(got))
	}
	b := got[0]
	if b.Temperature == nil || b.Humidity == nil || b.Pressure == nil {
		t.Fatalf("bucket = %+v, want all three metrics", b)
	}
	if b.Temperature.Mean != 25 {
		t.Errorf("temperature mean = %v, want 25 (mean of station means, not 22.5)", b.Temperature.Mean)
	}
	if b.Temperature.Min != 18 || b.Temperature.Max != 34 {
		t.Errorf("temperature min/max = %v/%v, want 18/34", b.Temperature.Min, b.Temperature.Max)
	}
	if b.Temperature.Stations != 2 || b.Temperature.Samples != 96 || b.Temperature.Rejected != 0 {
		t.Errorf("temperature counts = %+v, want 2 stations / 96 samples / 0 rejected", b.Temperature)
	}
	if want := 70.0; b.Humidity.Mean != want {
		t.Errorf("humidity mean = %v, want %v", b.Humidity.Mean, want)
	}
	if b.Humidity.Min != 55 || b.Humidity.Max != 90 {
		t.Errorf("humidity min/max = %v/%v, want 55/90", b.Humidity.Min, b.Humidity.Max)
	}
	if want := 1011.0; b.Pressure.Mean != want {
		t.Errorf("pressure mean = %v, want %v", b.Pressure.Mean, want)
	}
	if b.Pressure.Min != 1009 || b.Pressure.Max != 1013 {
		t.Errorf("pressure min/max = %v/%v, want 1009/1013", b.Pressure.Min, b.Pressure.Max)
	}
}

// TestMergeBucketsIsolatesMetrics is the rule the live incident asked for: a
// station whose pressure is missing still contributes temperature and humidity,
// and the missing metric is null rather than a zero.
func TestMergeBucketsIsolatesMetrics(t *testing.T) {
	start := time.Date(2026, 10, 9, 18, 0, 0, 0, time.UTC)
	got := mergeBuckets([]stationBucket{
		{
			Start:       start,
			Temperature: validMetric(20, 18, 22, 70),
			Humidity:    validMetric(60, 55, 65, 70),
			Pressure:    validMetric(1012, 1011, 1014, 70),
		},
		{
			// Dead barometer: pressure readings exist but none is plausible.
			Start:       start,
			Temperature: validMetric(30, 26, 34, 24),
			Humidity:    validMetric(80, 70, 90, 24),
			Pressure:    missingMetric(24),
		},
	})
	if len(got) != 1 {
		t.Fatalf("buckets = %d, want 1", len(got))
	}
	b := got[0]

	if b.Pressure == nil {
		t.Fatal("pressure is nil, want the healthy station's pressure")
	}
	if b.Pressure.Mean != 1012 || b.Pressure.Stations != 1 {
		t.Fatalf("pressure = %+v, want only the healthy station's value", b.Pressure)
	}
	if b.Pressure.Rejected != 24 {
		t.Fatalf("pressure rejected = %d, want the dead barometer's 24 readings", b.Pressure.Rejected)
	}
	if b.Temperature == nil || b.Temperature.Mean != 25 || b.Temperature.Stations != 2 {
		t.Fatalf("temperature = %+v, want both stations averaged to 25", b.Temperature)
	}
	if b.Humidity == nil || b.Humidity.Mean != 70 || b.Humidity.Stations != 2 {
		t.Fatalf("humidity = %+v, want both stations averaged to 70", b.Humidity)
	}
	if b.Temperature.Samples != 94 || b.Humidity.Samples != 94 {
		t.Fatalf("temperature/humidity samples = %d/%d, want 94 each",
			b.Temperature.Samples, b.Humidity.Samples)
	}
	if b.Temperature.Rejected != 0 || b.Humidity.Rejected != 0 {
		t.Fatalf("temperature/humidity rejected = %d/%d, want 0 each",
			b.Temperature.Rejected, b.Humidity.Rejected)
	}
}

func TestMergeBucketsOmitsBucketWhenNoMetricIsValid(t *testing.T) {
	start := time.Date(2026, 10, 9, 18, 0, 0, 0, time.UTC)
	if got := mergeBuckets([]stationBucket{{
		Start:       start,
		Temperature: missingMetric(20),
		Humidity:    missingMetric(20),
		Pressure:    missingMetric(20),
	}}); len(got) != 0 {
		t.Fatalf("buckets = %+v, want none", got)
	}
}

func TestMergeBucketsKeepsBucketWithASingleMetric(t *testing.T) {
	start := time.Date(2026, 10, 9, 18, 0, 0, 0, time.UTC)
	got := mergeBuckets([]stationBucket{{
		Start:       start,
		Temperature: missingMetric(3),
		Humidity:    validMetric(56.2, 44.3, 65.7, 9),
		Pressure:    missingMetric(3),
	}})
	if len(got) != 1 {
		t.Fatalf("buckets = %d, want 1", len(got))
	}
	if got[0].Temperature != nil || got[0].Pressure != nil {
		t.Fatalf("bucket = %+v, want temperature and pressure null", got[0])
	}
	if got[0].Humidity == nil || got[0].Humidity.Mean != 56.2 || got[0].Humidity.Samples != 9 {
		t.Fatalf("humidity = %+v, want the surviving metric", got[0].Humidity)
	}
}

func TestMergeBucketsGroupsAndSortsByStart(t *testing.T) {
	older := time.Date(2026, 10, 8, 18, 0, 0, 0, time.UTC)
	newer := older.Add(24 * time.Hour)
	row := func(start time.Time, temp float64, samples int) stationBucket {
		return stationBucket{
			Start:       start,
			Temperature: validMetric(temp, temp, temp, samples),
			Humidity:    validMetric(60, 60, 60, samples),
			Pressure:    validMetric(1010, 1010, 1010, samples),
		}
	}
	got := mergeBuckets([]stationBucket{
		row(newer, 30, 2), row(older, 10, 1), row(newer, 20, 4),
	})
	if len(got) != 2 {
		t.Fatalf("buckets = %d, want 2", len(got))
	}
	if !got[0].Start.Equal(older) || !got[1].Start.Equal(newer) {
		t.Fatalf("buckets out of order: %s then %s", got[0].Start, got[1].Start)
	}
	if got[1].Temperature.Mean != 25 || got[1].Temperature.Stations != 2 || got[1].Temperature.Samples != 6 {
		t.Fatalf("second bucket temperature = %+v, want 2 stations, 6 samples, mean 25", got[1].Temperature)
	}
	if empty := mergeBuckets(nil); empty == nil || len(empty) != 0 {
		t.Fatalf("mergeBuckets(nil) = %v, want empty non-nil slice", empty)
	}
}

func liveRow(deviceID string) database.GetLatestReadingsPerActiveDeviceRow {
	return database.GetLatestReadingsPerActiveDeviceRow{DeviceID: deviceID}
}

func setTemp(r database.GetLatestReadingsPerActiveDeviceRow, at time.Time, value float64) database.GetLatestReadingsPerActiveDeviceRow {
	r.TemperatureC = value
	r.TemperatureRecordedAt = pgtype.Timestamptz{Time: at, Valid: true}
	return r
}

func setHumidity(r database.GetLatestReadingsPerActiveDeviceRow, at time.Time, value float64) database.GetLatestReadingsPerActiveDeviceRow {
	r.RelativeHumidityPct = value
	r.HumidityRecordedAt = pgtype.Timestamptz{Time: at, Valid: true}
	return r
}

func setPressure(r database.GetLatestReadingsPerActiveDeviceRow, at time.Time, value float64) database.GetLatestReadingsPerActiveDeviceRow {
	r.PressureHpa = value
	r.PressureRecordedAt = pgtype.Timestamptz{Time: at, Valid: true}
	return r
}

func TestLatestReadingsLiveWindowBlanksPerMetric(t *testing.T) {
	now := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	cutoff := now.Add(-90 * time.Minute)

	row := setTemp(liveRow("a"), now.Add(-10*time.Minute), 28.2)
	row = setHumidity(row, now.Add(-10*time.Minute), 66)
	row = setPressure(row, now.Add(-3*time.Hour), 1010.8) // outside the window

	got := latestReadings([]database.GetLatestReadingsPerActiveDeviceRow{row})[0].liveWindow(cutoff)
	if !got.Temperature.Valid || !got.Humidity.Valid {
		t.Fatalf("reading = %+v, want temperature and humidity inside the window", got)
	}
	if got.Pressure.Valid {
		t.Fatalf("pressure = %+v, want it blanked as out of window", got.Pressure)
	}
	if !got.anyValid() {
		t.Fatal("anyValid = false, want true")
	}
}

func TestLatestReadingsPlausibleBlanksPerMetric(t *testing.T) {
	now := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	row := setTemp(liveRow("a"), now, 25)
	row = setHumidity(row, now, 60)
	row = setPressure(row, now, 619.8)

	got := latestReadings([]database.GetLatestReadingsPerActiveDeviceRow{row})[0].plausible()
	if !got.Temperature.Valid || !got.Humidity.Valid {
		t.Fatalf("reading = %+v, want the good metrics kept", got)
	}
	if got.Pressure.Valid {
		t.Fatalf("pressure = %+v, want the sentinel dropped", got.Pressure)
	}
}

func TestLatestReadingNewestAndAnyValid(t *testing.T) {
	now := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	row := setTemp(liveRow("a"), now.Add(-30*time.Minute), 25)
	row = setHumidity(row, now.Add(-5*time.Minute), 60)

	got := latestReadings([]database.GetLatestReadingsPerActiveDeviceRow{row})[0]
	newest, ok := got.newest()
	if !ok || !newest.Equal(now.Add(-5*time.Minute)) {
		t.Fatalf("newest = %v (ok=%v), want the humidity timestamp", newest, ok)
	}
	if empty := (latestReading{}); empty.anyValid() {
		t.Fatal("zero reading reports anyValid")
	}
	if _, ok := (latestReading{}).newest(); ok {
		t.Fatal("zero reading reports a newest timestamp")
	}
}

func TestAggregateMetric(t *testing.T) {
	temp := func(v float64) latestReading {
		return latestReading{Temperature: metricReading{Valid: true, Value: v}}
	}
	got := aggregateMetric([]latestReading{temp(26.8), temp(27.4)}, func(r latestReading) metricReading { return r.Temperature })
	if got == nil || got.Mean != 27.1 || got.Min != 26.8 || got.Max != 27.4 || got.Stations != 2 {
		t.Fatalf("stat = %+v, want mean 27.1 min 26.8 max 27.4 over 2 stations", got)
	}

	// A station without the metric contributes nothing, not a zero.
	noPressure := latestReading{Temperature: metricReading{Valid: true, Value: 20}}
	withPressure := latestReading{Pressure: metricReading{Valid: true, Value: 1012}}
	pressure := aggregateMetric([]latestReading{noPressure, withPressure}, func(r latestReading) metricReading { return r.Pressure })
	if pressure == nil || pressure.Mean != 1012 || pressure.Stations != 1 {
		t.Fatalf("pressure = %+v, want only the contributing station", pressure)
	}

	if none := aggregateMetric(nil, func(r latestReading) metricReading { return r.Temperature }); none != nil {
		t.Fatalf("aggregateMetric(no rows) = %+v, want nil", none)
	}
}

func TestETagFor(t *testing.T) {
	newest := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	current := etagFor("current", "", &newest)
	want := fmt.Sprintf("W/\"current-%d\"", newest.UnixNano())
	if current != want {
		t.Fatalf("current etag = %s, want %s", current, want)
	}
	withRange := etagFor("readings", RangeWeek, &newest)
	if withRange == current {
		t.Fatal("range is not part of the readings ETag")
	}
	if empty := etagFor("readings", RangeDay, nil); empty != `W/"readings-day-empty"` {
		t.Fatalf("empty etag = %s", empty)
	}
}

func TestIfNoneMatchMatches(t *testing.T) {
	cases := []struct {
		header string
		etag   string
		want   bool
	}{
		{"", `W/"current-1"`, false},
		{`W/"current-1"`, `W/"current-1"`, true},
		{`"current-1"`, `W/"current-1"`, true},
		{`W/"other", W/"current-1"`, `W/"current-1"`, true},
		{`W/"other"`, `W/"current-1"`, false},
		{"*", `W/"current-1"`, true},
	}
	for _, tc := range cases {
		if got := IfNoneMatchMatches(tc.header, tc.etag); got != tc.want {
			t.Errorf("IfNoneMatchMatches(%q, %q) = %v, want %v", tc.header, tc.etag, got, tc.want)
		}
	}
}

func TestCacheRespectsTTL(t *testing.T) {
	cache := NewCache(time.Minute)
	now := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	cache.Set("current", []byte(`{}`), `W/"current-1"`, now)

	if _, etag, ok := cache.Get("current", now.Add(30*time.Second)); !ok || etag != `W/"current-1"` {
		t.Fatalf("entry missing inside TTL (ok=%v etag=%q)", ok, etag)
	}
	if _, _, ok := cache.Get("current", now.Add(61*time.Second)); ok {
		t.Fatal("entry survived its TTL")
	}
	if _, _, ok := cache.Get("readings:day", now); ok {
		t.Fatal("unknown key reported a hit")
	}
}
