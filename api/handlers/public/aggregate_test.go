package public

import (
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/raiyan/weather-station/api/database"
	"github.com/raiyan/weather-station/api/models"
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

func TestAggregateStat(t *testing.T) {
	got := aggregateStat([]float64{28.2, 29.0})
	if got.Mean != 28.6 || got.Min != 28.2 || got.Max != 29.0 {
		t.Fatalf("aggregateStat = %+v, want mean 28.6 min 28.2 max 29.0", got)
	}

	single := aggregateStat([]float64{1011.35})
	if single.Mean != single.Min || single.Mean != single.Max || single.Mean != 1011.4 {
		t.Fatalf("aggregateStat single = %+v, want everything 1011.4", single)
	}

	if empty := aggregateStat(nil); empty.Mean != 0 || empty.Min != 0 || empty.Max != 0 {
		t.Fatalf("aggregateStat(nil) = %+v, want zero value", empty)
	}
}

// TestMergeBucketsWeightsStationsEqually is the rule that matters: with one
// station sampling every 20 minutes (72 samples, mean 20) and one sampling
// hourly (24 samples, mean 30), the bucket mean must be 25 — the mean of the two
// station means — and not 22.5, which is what averaging raw rows would give.
func TestMergeBucketsWeightsStationsEqually(t *testing.T) {
	start := time.Date(2026, 10, 9, 18, 0, 0, 0, time.UTC)
	got := mergeBuckets([]stationBucket{
		{
			Start:       start,
			Samples:     72,
			Temperature: stationStat{Mean: 20, Min: 18, Max: 22},
			Humidity:    stationStat{Mean: 60, Min: 55, Max: 65},
			Pressure:    stationStat{Mean: 1010, Min: 1009, Max: 1011},
		},
		{
			Start:       start,
			Samples:     24,
			Temperature: stationStat{Mean: 30, Min: 26, Max: 34},
			Humidity:    stationStat{Mean: 80, Min: 70, Max: 90},
			Pressure:    stationStat{Mean: 1012, Min: 1011, Max: 1013},
		},
	})

	if len(got) != 1 {
		t.Fatalf("buckets = %d, want 1", len(got))
	}
	b := got[0]
	if b.Stations != 2 {
		t.Errorf("stations = %d, want 2", b.Stations)
	}
	if b.Samples != 96 {
		t.Errorf("samples = %d, want 96", b.Samples)
	}
	if b.Temperature.Mean != 25 {
		t.Errorf("temperature mean = %v, want 25 (mean of station means, not 22.5 row mean)", b.Temperature.Mean)
	}
	if b.Temperature.Min != 18 || b.Temperature.Max != 34 {
		t.Errorf("temperature min/max = %v/%v, want 18/34 over raw readings", b.Temperature.Min, b.Temperature.Max)
	}
	if b.Humidity.Mean != 70 || b.Humidity.Min != 55 || b.Humidity.Max != 90 {
		t.Errorf("humidity = %+v, want mean 70 min 55 max 90", b.Humidity)
	}
	if b.Pressure.Mean != 1011 || b.Pressure.Min != 1009 || b.Pressure.Max != 1013 {
		t.Errorf("pressure = %+v, want mean 1011 min 1009 max 1013", b.Pressure)
	}
}

func TestMergeBucketsGroupsAndSortsByStart(t *testing.T) {
	older := time.Date(2026, 10, 8, 18, 0, 0, 0, time.UTC)
	newer := older.Add(24 * time.Hour)
	plausible := func(temp float64) stationBucket {
		return stationBucket{
			Temperature: stationStat{Mean: temp, Min: temp, Max: temp},
			Humidity:    stationStat{Mean: 60, Min: 60, Max: 60},
			Pressure:    stationStat{Mean: 1010, Min: 1010, Max: 1010},
		}
	}
	second := plausible(30)
	second.Start = newer
	second.Samples = 2
	first := plausible(10)
	first.Start = older
	first.Samples = 1
	third := plausible(20)
	third.Start = newer
	third.Samples = 4

	got := mergeBuckets([]stationBucket{second, first, third})

	if len(got) != 2 {
		t.Fatalf("buckets = %d, want 2", len(got))
	}
	if !got[0].Start.Equal(older) || !got[1].Start.Equal(newer) {
		t.Fatalf("buckets out of order: %s then %s", got[0].Start, got[1].Start)
	}
	if got[1].Stations != 2 || got[1].Samples != 6 || got[1].Temperature.Mean != 25 {
		t.Fatalf("second bucket = %+v, want 2 stations, 6 samples, mean 25", got[1])
	}
	if empty := mergeBuckets(nil); empty == nil || len(empty) != 0 {
		t.Fatalf("mergeBuckets(nil) = %v, want empty non-nil slice", empty)
	}
}

func TestFoldStatEmpty(t *testing.T) {
	if got := foldStat(nil); got.Mean != 0 || got.Min != 0 || got.Max != 0 {
		t.Fatalf("foldStat(nil) = %+v, want zero value", got)
	}
}

func TestFilterLive(t *testing.T) {
	now := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	cutoff := now.Add(-90 * time.Minute)
	rows := []database.GetLatestReadingsPerActiveDeviceRow{
		{DeviceID: "a", RecordedAt: pgtype.Timestamptz{Time: now.Add(-10 * time.Minute), Valid: true}},
		{DeviceID: "b", RecordedAt: pgtype.Timestamptz{Time: cutoff, Valid: true}},                   // exactly on the edge: keep
		{DeviceID: "c", RecordedAt: pgtype.Timestamptz{Time: cutoff.Add(-time.Second), Valid: true}}, // just outside: drop
		{DeviceID: "d", RecordedAt: pgtype.Timestamptz{Valid: false}},
	}

	got := filterLive(rows, cutoff)
	if len(got) != 2 {
		t.Fatalf("kept %d rows, want 2", len(got))
	}
	if got[0].DeviceID != "a" || got[1].DeviceID != "b" {
		t.Fatalf("kept %q and %q, want a and b", got[0].DeviceID, got[1].DeviceID)
	}
}

func TestNewestReading(t *testing.T) {
	now := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	rows := []database.GetLatestReadingsPerActiveDeviceRow{
		{RecordedAt: pgtype.Timestamptz{Time: now.Add(-30 * time.Minute), Valid: true}},
		{RecordedAt: pgtype.Timestamptz{Time: now.Add(-5 * time.Minute), Valid: true}},
	}
	newest := newestReading(rows)
	if newest == nil || !newest.Equal(now.Add(-5*time.Minute)) {
		t.Fatalf("newestReading = %v, want %s", newest, now.Add(-5*time.Minute))
	}
	if got := newestReading(nil); got != nil {
		t.Fatalf("newestReading(nil) = %v, want nil", got)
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

func TestIsPlausibleReading(t *testing.T) {
	cases := []struct {
		name        string
		temperature float64
		humidity    float64
		pressure    float64
		want        bool
	}{
		{"ordinary reading", 28.2, 66, 1010.8, true},
		{"AHT20 read failure frame", -50, 0, 1010.8, false},
		{"0 % humidity sentinel alone", 25, 0, 1010.8, false},
		{"broken BMP280 pressure", 25, 60, 619.8, false},
		{"coldest allowed", -40, 60, 1010, true},
		{"coldest allowed minus a tenth", -40.1, 60, 1010, false},
		{"hottest allowed", 60, 60, 1010, true},
		{"hottest allowed plus a tenth", 60.1, 60, 1010, false},
		{"driest allowed", 25, 0.1, 1010, true},
		{"saturated but allowed", 25, 100, 1010, true},
		{"over saturation", 25, 100.1, 1010, false},
		{"lowest pressure allowed", 25, 60, 800, true},
		{"below the pressure floor", 25, 60, 799.9, false},
		{"highest pressure allowed", 25, 60, 1100, true},
		{"above the pressure ceiling", 25, 60, 1100.1, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsPlausibleReading(tc.temperature, tc.humidity, tc.pressure); got != tc.want {
				t.Fatalf("IsPlausibleReading(%v, %v, %v) = %v, want %v",
					tc.temperature, tc.humidity, tc.pressure, got, tc.want)
			}
		})
	}
}

func TestPlausibleReadingsDropsSentinels(t *testing.T) {
	now := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	rows := []database.GetLatestReadingsPerActiveDeviceRow{
		{DeviceID: "a", RecordedAt: pgtype.Timestamptz{Time: now, Valid: true}, TemperatureC: 28.2, RelativeHumidityPct: 66, PressureHpa: 1010.8},
		{DeviceID: "b", RecordedAt: pgtype.Timestamptz{Time: now, Valid: true}, TemperatureC: -50, RelativeHumidityPct: 0, PressureHpa: 1010.8},
		{DeviceID: "c", RecordedAt: pgtype.Timestamptz{Time: now, Valid: true}, TemperatureC: 25, RelativeHumidityPct: 60, PressureHpa: 619.8},
	}
	got := plausibleReadings(rows)
	if len(got) != 1 || got[0].DeviceID != "a" {
		t.Fatalf("kept %d rows, want only the plausible one", len(got))
	}
}

// TestMergeBucketsDropsImplausibleStationRows proves a summary carrying sentinel
// extremes cannot reach the bucket stats or the station count, and that its
// readings are reported as rejected rather than samples.
func TestMergeBucketsDropsImplausibleStationRows(t *testing.T) {
	start := time.Date(2026, 10, 9, 18, 0, 0, 0, time.UTC)
	good := stationBucket{
		Start:       start,
		Samples:     70,
		Rejected:    2,
		Temperature: stationStat{Mean: 28, Min: 20, Max: 34},
		Humidity:    stationStat{Mean: 60, Min: 55, Max: 65},
		Pressure:    stationStat{Mean: 1012, Min: 1011, Max: 1014},
	}
	// What a station row looks like if read-failure frames were aggregated:
	// -50 °C, 0 % and 619.8 hPa would drag every statistic with them.
	poisoned := stationBucket{
		Start:       start,
		Samples:     40,
		Temperature: stationStat{Mean: 12.3, Min: -50, Max: 31},
		Humidity:    stationStat{Mean: 40, Min: 0, Max: 88},
		Pressure:    stationStat{Mean: 844.6, Min: 619.8, Max: 1014.2},
	}

	got := mergeBuckets([]stationBucket{good, poisoned})
	if len(got) != 1 {
		t.Fatalf("buckets = %d, want 1", len(got))
	}
	b := got[0]
	if b.Stations != 1 {
		t.Fatalf("stations = %d, want 1: the poisoned station must not be counted", b.Stations)
	}
	if b.Samples != 70 {
		t.Fatalf("samples = %d, want 70: only plausible readings are aggregated", b.Samples)
	}
	if b.Rejected != 42 {
		t.Fatalf("rejected = %d, want 42 (2 dropped + the 40 from the poisoned station)", b.Rejected)
	}
	if want := (models.PublicBucketStat{Mean: 28, Min: 20, Max: 34}); b.Temperature != want {
		t.Fatalf("temperature = %+v, want %+v (no -50 anywhere)", b.Temperature, want)
	}
	if want := (models.PublicBucketStat{Mean: 60, Min: 55, Max: 65}); b.Humidity != want {
		t.Fatalf("humidity = %+v, want %+v (no 0 anywhere)", b.Humidity, want)
	}
	if want := (models.PublicBucketStat{Mean: 1012, Min: 1011, Max: 1014}); b.Pressure != want {
		t.Fatalf("pressure = %+v, want %+v (no 619.8 anywhere)", b.Pressure, want)
	}
}

func TestMergeBucketsOmitsBucketWhenNoStationIsPlausible(t *testing.T) {
	start := time.Date(2026, 10, 9, 18, 0, 0, 0, time.UTC)
	poisoned := stationBucket{
		Start:       start,
		Samples:     40,
		Temperature: stationStat{Mean: -50, Min: -50, Max: -50},
		Humidity:    stationStat{Mean: 0, Min: 0, Max: 0},
		Pressure:    stationStat{Mean: 1010, Min: 1010, Max: 1010},
	}
	if got := mergeBuckets([]stationBucket{poisoned}); len(got) != 0 {
		t.Fatalf("buckets = %+v, want none: a bucket with no valid readings is omitted", got)
	}
}
