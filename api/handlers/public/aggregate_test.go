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
	got := mergeBuckets([]stationBucket{
		{Start: newer, Samples: 2, Temperature: stationStat{Mean: 30, Min: 30, Max: 30}},
		{Start: older, Samples: 1, Temperature: stationStat{Mean: 10, Min: 10, Max: 10}},
		{Start: newer, Samples: 4, Temperature: stationStat{Mean: 20, Min: 20, Max: 20}},
	})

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
