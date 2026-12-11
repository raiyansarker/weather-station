package public

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/raiyan/weather-station/api/config"
	"github.com/raiyan/weather-station/api/database"
	"github.com/raiyan/weather-station/api/internal/testdb"
	"github.com/raiyan/weather-station/api/models"
)

var testNow = time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)

// Statement fragments, used to route the fake database to canned answers.
const (
	matchCountActive = "count(*)::bigint FROM devices"
	matchObserving   = "min(recorded_at)"
	matchLatest      = "LEFT JOIN LATERAL"
	matchHourly      = "date_trunc('hour'"
	matchDaily       = "date_trunc('day'"
	matchNewest      = "max(r.recorded_at)"
)

func testTimestamp(at time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: at, Valid: true}
}

// liveValue is one live metric in the fake: a value and the timestamp of the
// reading it came from. A nil liveValue means the SQL found no valid value for
// that metric, which is how a dead sensor shows up.
type liveValue struct {
	At    time.Time
	Value float64
}

func live(at time.Time, value float64) *liveValue { return &liveValue{At: at, Value: value} }

// latestRow is shaped like database.GetLatestReadingsPerActiveDeviceRow: each
// metric carries its own value and timestamp.
func latestRow(deviceID string, temperature, humidity, pressure *liveValue) []any {
	field := func(v *liveValue) (float64, any) {
		if v == nil {
			return 0, nil // NULL timestamp -> pgtype stays invalid
		}
		return v.Value, testTimestamp(v.At)
	}
	tv, tat := field(temperature)
	hv, hat := field(humidity)
	pv, pat := field(pressure)
	return []any{deviceID, tv, tat, hv, hat, pv, pat}
}

// rowMetric is one metric's stage-one SQL row. Samples 0 is how the query reports
// "no plausible value for this metric" (it COALESCEs the aggregate).
type rowMetric struct {
	Mean     float64
	Min      float64
	Max      float64
	Samples  int64
	Rejected int64
}

func rowStats(meanValue, minValue, maxValue float64, samples int64) rowMetric {
	return rowMetric{Mean: meanValue, Min: minValue, Max: maxValue, Samples: samples}
}

func rowMissing(rejected int64) rowMetric { return rowMetric{Rejected: rejected} }

func (m rowMetric) rejected(rejected int64) rowMetric { m.Rejected = rejected; return m }

// summaryRow is shaped like database.GetHourlyStationSummariesRow and
// database.GetDailyStationSummariesRow.
func summaryRow(start time.Time, deviceID string, temperature, humidity, pressure rowMetric) []any {
	return []any{
		testTimestamp(start), deviceID,
		temperature.Mean, temperature.Min, temperature.Max, temperature.Samples, temperature.Rejected,
		humidity.Mean, humidity.Min, humidity.Max, humidity.Samples, humidity.Rejected,
		pressure.Mean, pressure.Min, pressure.Max, pressure.Samples, pressure.Rejected,
	}
}

func newTestHandler(db *testdb.DB, now time.Time) *Handler {
	h := NewHandler(database.New(db), config.PublicConfig{
		StationTZ:  "Asia/Dhaka",
		LiveWindow: 90 * time.Minute,
		CacheTTL:   time.Minute,
	})
	h.Now = func() time.Time { return now }
	return h
}

func newTestApp(h *Handler) *fiber.App {
	app := fiber.New()
	app.Get("/api/v1/public/current", h.GetCurrent)
	app.Get("/api/v1/public/readings", h.GetReadings)
	return app
}

func get(t *testing.T, app *fiber.App, path string, headers map[string]string) (int, http.Header, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test(%s): %v", path, err)
	}
	defer resp.Body.Close() //nolint:errcheck
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp.StatusCode, resp.Header, string(body)
}

func decodeCurrent(t *testing.T, body string) models.PublicCurrentResponse {
	t.Helper()
	var resp models.PublicCurrentResponse
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatalf("decode current: %v (body %s)", err, body)
	}
	return resp
}

func decodeReadings(t *testing.T, body string) models.PublicReadingsResponse {
	t.Helper()
	var resp models.PublicReadingsResponse
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatalf("decode readings: %v (body %s)", err, body)
	}
	return resp
}

// currentObject exposes the raw JSON of the current object, so a test can prove a
// null metric is present as an explicit null rather than an omitted key.
func currentObject(t *testing.T, body string) map[string]json.RawMessage {
	t.Helper()
	var raw struct {
		Current map[string]json.RawMessage `json:"current"`
	}
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		t.Fatalf("decode raw current: %v (body %s)", err, body)
	}
	return raw.Current
}

func assertErrorBody(t *testing.T, body string, wantCode int) {
	t.Helper()
	var resp models.ErrorResponse
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatalf("decode error body: %v (body %s)", err, body)
	}
	if resp.Code != wantCode {
		t.Fatalf("error code = %d, want %d (body %s)", resp.Code, wantCode, body)
	}
	if resp.Error == "" {
		t.Fatalf("error message is empty (body %s)", body)
	}
}

func assertNoDeviceIdentifiers(t *testing.T, body string) {
	t.Helper()
	for _, needle := range []string{"device_id", "station-a", "station-b", "public_key", "ssid", "ip\""} {
		if strings.Contains(body, needle) {
			t.Fatalf("public payload leaks %q: %s", needle, body)
		}
	}
}

func TestGetCurrentReportsEachMetricIndependently(t *testing.T) {
	db := testdb.New(
		testdb.Handler{Match: matchCountActive, Row: []any{int64(3)}},
		testdb.Handler{Match: matchObserving, Row: []any{testTimestamp(testNow.AddDate(-1, 0, 0))}},
		testdb.Handler{Match: matchLatest, Rows: [][]any{
			latestRow("station-a", live(testNow.Add(-10*time.Minute), 28.2), live(testNow.Add(-10*time.Minute), 66.0), live(testNow.Add(-10*time.Minute), 1010.8)),
			latestRow("station-b", live(testNow.Add(-5*time.Minute), 29.0), live(testNow.Add(-5*time.Minute), 71.2), live(testNow.Add(-5*time.Minute), 1012.0)),
		}},
	)
	status, header, body := get(t, newTestApp(newTestHandler(db, testNow)), "/api/v1/public/current", nil)

	if status != fiber.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", status, body)
	}
	if got := header.Get(fiber.HeaderCacheControl); got != cacheControlValue {
		t.Fatalf("Cache-Control = %q, want %q", got, cacheControlValue)
	}
	if etag := header.Get(fiber.HeaderETag); !strings.HasPrefix(etag, `W/"current-`) {
		t.Fatalf("ETag = %q, want a current-tagged validator", etag)
	}

	resp := decodeCurrent(t, body)
	if resp.Network.Stations != 3 || resp.Network.StationsReporting != 2 {
		t.Fatalf("stations = %d/%d, want 3 active and 2 reporting", resp.Network.Stations, resp.Network.StationsReporting)
	}
	if len(resp.Network.Sensors) != 2 || resp.Network.Timezone != "Asia/Dhaka" || resp.Network.CadenceMinutes != 60 {
		t.Fatalf("network = %+v, want the fixed network identity", resp.Network)
	}
	if resp.Stale {
		t.Fatal("stale = true, want false while both stations report")
	}
	if resp.Current.RecordedAt == nil || !resp.Current.RecordedAt.Equal(testNow.Add(-5*time.Minute)) {
		t.Fatalf("recorded_at = %v, want the newest contributing timestamp", resp.Current.RecordedAt)
	}
	assertMetricStat(t, "temperature", resp.Current.TemperatureC, models.PublicMetricStat{Mean: 28.6, Min: 28.2, Max: 29.0, Stations: 2})
	assertMetricStat(t, "humidity", resp.Current.RelativeHumidityPct, models.PublicMetricStat{Mean: 68.6, Min: 66.0, Max: 71.2, Stations: 2})
	assertMetricStat(t, "pressure", resp.Current.PressureHpa, models.PublicMetricStat{Mean: 1011.4, Min: 1010.8, Max: 1012.0, Stations: 2})
	if resp.ObservingSince == nil || !resp.ObservingSince.Equal(testNow.AddDate(-1, 0, 0)) {
		t.Fatalf("observing_since = %v, want the oldest reading", resp.ObservingSince)
	}
	assertNoDeviceIdentifiers(t, body)
}

func assertMetricStat(t *testing.T, name string, got *models.PublicMetricStat, want models.PublicMetricStat) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s = null, want %+v", name, want)
	}
	if *got != want {
		t.Fatalf("%s = %+v, want %+v", name, *got, want)
	}
}

// TestGetCurrentKeepsHealthySensorsWhenBarometerIsDead is the incident: a station
// whose BMP280 always reports 619.8 hPa must still contribute temperature and
// humidity, and pressure must come from the healthy station alone.
func TestGetCurrentKeepsHealthySensorsWhenBarometerIsDead(t *testing.T) {
	cases := []struct {
		name string
		// deadPressure is what the SQL hands the handler for the dead barometer:
		// no row at all (NULL), or the sentinel itself if the filter regressed.
		deadPressure *liveValue
	}{
		{"SQL returns no pressure for the dead barometer", nil},
		{"a sentinel that reaches the handler is dropped per metric", live(testNow.Add(-6*time.Minute), 619.8)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := testdb.New(
				testdb.Handler{Match: matchCountActive, Row: []any{int64(2)}},
				testdb.Handler{Match: matchObserving, Row: []any{testTimestamp(testNow.Add(-24 * time.Hour))}},
				testdb.Handler{Match: matchLatest, Rows: [][]any{
					latestRow("station-a",
						live(testNow.Add(-10*time.Minute), 26.8),
						live(testNow.Add(-10*time.Minute), 58.0),
						live(testNow.Add(-10*time.Minute), 1014.2)),
					latestRow("station-b",
						live(testNow.Add(-6*time.Minute), 27.4),
						live(testNow.Add(-6*time.Minute), 60.4),
						tc.deadPressure),
				}},
			)
			status, _, body := get(t, newTestApp(newTestHandler(db, testNow)), "/api/v1/public/current", nil)
			if status != fiber.StatusOK {
				t.Fatalf("status = %d, want 200 (body %s)", status, body)
			}

			resp := decodeCurrent(t, body)
			if resp.Stale {
				t.Fatal("stale = true: a dead barometer must not black out the whole snapshot")
			}
			if resp.Network.StationsReporting != 2 {
				t.Fatalf("stations_reporting = %d, want 2 (both stations still report)", resp.Network.StationsReporting)
			}
			assertMetricStat(t, "temperature", resp.Current.TemperatureC,
				models.PublicMetricStat{Mean: 27.1, Min: 26.8, Max: 27.4, Stations: 2})
			assertMetricStat(t, "humidity", resp.Current.RelativeHumidityPct,
				models.PublicMetricStat{Mean: 59.2, Min: 58.0, Max: 60.4, Stations: 2})
			assertMetricStat(t, "pressure", resp.Current.PressureHpa,
				models.PublicMetricStat{Mean: 1014.2, Min: 1014.2, Max: 1014.2, Stations: 1})
		})
	}
}

// TestGetCurrentPublishesNullWhenNobodyCanMeasureMetric: with no valid pressure
// anywhere the key is present and null, not omitted and not a zero.
func TestGetCurrentPublishesNullWhenNobodyCanMeasureMetric(t *testing.T) {
	db := testdb.New(
		testdb.Handler{Match: matchCountActive, Row: []any{int64(2)}},
		testdb.Handler{Match: matchObserving, Row: []any{testTimestamp(testNow.Add(-24 * time.Hour))}},
		testdb.Handler{Match: matchLatest, Rows: [][]any{
			latestRow("station-a", live(testNow.Add(-10*time.Minute), 26.8), live(testNow.Add(-10*time.Minute), 58.0), nil),
			latestRow("station-b", live(testNow.Add(-6*time.Minute), 27.4), live(testNow.Add(-6*time.Minute), 60.4), nil),
		}},
	)
	status, _, body := get(t, newTestApp(newTestHandler(db, testNow)), "/api/v1/public/current", nil)
	if status != fiber.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", status, body)
	}

	raw := currentObject(t, body)
	if got, present := raw["pressure_hpa"]; !present || string(got) != "null" {
		t.Fatalf("pressure_hpa = %s (present=%v), want an explicit null", got, present)
	}
	resp := decodeCurrent(t, body)
	if resp.Current.PressureHpa != nil {
		t.Fatalf("pressure = %+v, want nil", resp.Current.PressureHpa)
	}
	if resp.Network.StationsReporting != 2 || resp.Stale {
		t.Fatalf("reporting = %d, stale = %v, want 2 and false", resp.Network.StationsReporting, resp.Stale)
	}
	if resp.Current.TemperatureC == nil || resp.Current.TemperatureC.Stations != 2 {
		t.Fatalf("temperature = %+v, want both stations", resp.Current.TemperatureC)
	}
}

// TestGetCurrentCarriesPerMetricStationCounts: three stations with different
// sensor availability produce different contributors per metric.
func TestGetCurrentCarriesPerMetricStationCounts(t *testing.T) {
	db := testdb.New(
		testdb.Handler{Match: matchCountActive, Row: []any{int64(3)}},
		testdb.Handler{Match: matchObserving, Row: []any{testTimestamp(testNow.Add(-24 * time.Hour))}},
		testdb.Handler{Match: matchLatest, Rows: [][]any{
			latestRow("station-a", live(testNow.Add(-3*time.Minute), 20), live(testNow.Add(-3*time.Minute), 50), live(testNow.Add(-3*time.Minute), 1010)),
			latestRow("station-b", live(testNow.Add(-2*time.Minute), 30), nil, nil),
			latestRow("station-c", nil, live(testNow.Add(-time.Minute), 70), nil),
		}},
	)
	status, _, body := get(t, newTestApp(newTestHandler(db, testNow)), "/api/v1/public/current", nil)
	if status != fiber.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", status, body)
	}

	resp := decodeCurrent(t, body)
	if resp.Network.StationsReporting != 3 {
		t.Fatalf("stations_reporting = %d, want 3 (each station has at least one metric)", resp.Network.StationsReporting)
	}
	assertMetricStat(t, "temperature", resp.Current.TemperatureC,
		models.PublicMetricStat{Mean: 25, Min: 20, Max: 30, Stations: 2})
	assertMetricStat(t, "humidity", resp.Current.RelativeHumidityPct,
		models.PublicMetricStat{Mean: 60, Min: 50, Max: 70, Stations: 2})
	assertMetricStat(t, "pressure", resp.Current.PressureHpa,
		models.PublicMetricStat{Mean: 1010, Min: 1010, Max: 1010, Stations: 1})
	if !resp.Current.RecordedAt.Equal(testNow.Add(-time.Minute)) {
		t.Fatalf("recorded_at = %s, want the newest of all contributing metrics", resp.Current.RecordedAt)
	}
}

func TestGetCurrentDropsMetricsOutsideLiveWindow(t *testing.T) {
	db := testdb.New(
		testdb.Handler{Match: matchCountActive, Row: []any{int64(2)}},
		testdb.Handler{Match: matchObserving, Row: []any{testTimestamp(testNow.Add(-48 * time.Hour))}},
		testdb.Handler{Match: matchLatest, Rows: [][]any{
			latestRow("station-a",
				live(testNow.Add(-10*time.Minute), 28.2),
				live(testNow.Add(-10*time.Minute), 66.0),
				live(testNow.Add(-10*time.Minute), 1010.8)),
			// Two hours old: past the 90 minute window, so nothing survives.
			latestRow("station-b",
				live(testNow.Add(-2*time.Hour), 29.0),
				live(testNow.Add(-2*time.Hour), 71.2),
				live(testNow.Add(-2*time.Hour), 1012.0)),
		}},
	)
	status, _, body := get(t, newTestApp(newTestHandler(db, testNow)), "/api/v1/public/current", nil)
	if status != fiber.StatusOK {
		t.Fatalf("status = %d, want 200", status)
	}

	resp := decodeCurrent(t, body)
	if resp.Network.StationsReporting != 1 || resp.Stale {
		t.Fatalf("reporting = %d, stale = %v, want only the fresh station", resp.Network.StationsReporting, resp.Stale)
	}
	for name, stat := range map[string]*models.PublicMetricStat{
		"temperature": resp.Current.TemperatureC,
		"humidity":    resp.Current.RelativeHumidityPct,
		"pressure":    resp.Current.PressureHpa,
	} {
		if stat == nil || stat.Stations != 1 {
			t.Fatalf("%s = %+v, want a single contributing station", name, stat)
		}
	}
}

func TestGetCurrentStaleWhenNoMetricIsLive(t *testing.T) {
	db := testdb.New(
		testdb.Handler{Match: matchCountActive, Row: []any{int64(2)}},
		testdb.Handler{Match: matchObserving, Row: []any{testTimestamp(testNow.Add(-72 * time.Hour))}},
		testdb.Handler{Match: matchLatest, Rows: [][]any{
			latestRow("station-a", nil, nil, nil),
			latestRow("station-b", live(testNow.Add(-5*time.Hour), 25), nil, nil),
		}},
	)
	status, _, body := get(t, newTestApp(newTestHandler(db, testNow)), "/api/v1/public/current", nil)
	if status != fiber.StatusOK {
		t.Fatalf("status = %d, want 200", status)
	}

	resp := decodeCurrent(t, body)
	if !resp.Stale || resp.Network.StationsReporting != 0 {
		t.Fatalf("stale = %v, reporting = %d, want a stale empty snapshot", resp.Stale, resp.Network.StationsReporting)
	}
	raw := currentObject(t, body)
	for _, key := range []string{"temperature_c", "relative_humidity_pct", "pressure_hpa", "recorded_at"} {
		value, present := raw[key]
		if !present || string(value) != "null" {
			t.Fatalf("%s = %s (present=%v), want an explicit null", key, value, present)
		}
	}
}

func TestGetCurrentUnavailable(t *testing.T) {
	t.Run("no active stations", func(t *testing.T) {
		db := testdb.New(testdb.Handler{Match: matchCountActive, Row: []any{int64(0)}})
		status, _, body := get(t, newTestApp(newTestHandler(db, testNow)), "/api/v1/public/current", nil)
		if status != fiber.StatusServiceUnavailable {
			t.Fatalf("status = %d, want 503", status)
		}
		assertErrorBody(t, body, fiber.StatusServiceUnavailable)
	})

	t.Run("no readings yet", func(t *testing.T) {
		db := testdb.New(
			testdb.Handler{Match: matchCountActive, Row: []any{int64(2)}},
			testdb.Handler{Match: matchObserving, Row: []any{nil}},
		)
		status, _, body := get(t, newTestApp(newTestHandler(db, testNow)), "/api/v1/public/current", nil)
		if status != fiber.StatusServiceUnavailable {
			t.Fatalf("status = %d, want 503", status)
		}
		assertErrorBody(t, body, fiber.StatusServiceUnavailable)
	})
}

func TestGetCurrentRevalidatesWithoutRefetching(t *testing.T) {
	db := testdb.New(
		testdb.Handler{Match: matchCountActive, Row: []any{int64(2)}},
		testdb.Handler{Match: matchObserving, Row: []any{testTimestamp(testNow.Add(-24 * time.Hour))}},
		testdb.Handler{Match: matchLatest, Rows: [][]any{
			latestRow("station-a", live(testNow.Add(-10*time.Minute), 28.2), nil, nil),
		}},
	)
	app := newTestApp(newTestHandler(db, testNow))

	status, header, _ := get(t, app, "/api/v1/public/current", nil)
	if status != fiber.StatusOK {
		t.Fatalf("first status = %d, want 200", status)
	}
	etag := header.Get(fiber.HeaderETag)
	queriesAfterFirst := db.Calls()

	status, header, body := get(t, app, "/api/v1/public/current", map[string]string{
		fiber.HeaderIfNoneMatch: etag,
	})
	if status != fiber.StatusNotModified {
		t.Fatalf("revalidation status = %d, want 304", status)
	}
	if body != "" {
		t.Fatalf("304 carried a body: %q", body)
	}
	if got := header.Get(fiber.HeaderETag); got != etag {
		t.Fatalf("304 ETag = %q, want %q", got, etag)
	}
	if db.Calls() != queriesAfterFirst {
		t.Fatalf("304 issued %d extra queries", db.Calls()-queriesAfterFirst)
	}
}

func TestGetCurrentInvalidTimezone(t *testing.T) {
	h := NewHandler(database.New(testdb.New()), config.PublicConfig{
		StationTZ:  "Not/ARealZone",
		LiveWindow: time.Minute,
		CacheTTL:   time.Minute,
	})
	status, _, body := get(t, newTestApp(h), "/api/v1/public/current", nil)
	if status != fiber.StatusBadRequest {
		t.Fatalf("status = %d, want 400", status)
	}
	assertErrorBody(t, body, fiber.StatusBadRequest)
}

func TestGetReadingsTwoStageMeanPerMetric(t *testing.T) {
	// 2026-10-10T00:00+06:00, i.e. the local day boundary in Dhaka.
	dayStart := time.Date(2026, 10, 9, 18, 0, 0, 0, time.UTC)
	db := testdb.New(
		testdb.Handler{Match: matchCountActive, Row: []any{int64(3)}},
		testdb.Handler{Match: matchDaily, Rows: [][]any{
			summaryRow(dayStart, "station-a",
				rowStats(20, 18, 22, 72),
				rowStats(60, 55, 65, 72),
				rowStats(1010, 1009, 1011, 72)),
			summaryRow(dayStart, "station-b",
				rowStats(30, 26, 34, 24),
				rowStats(80, 70, 90, 24),
				rowStats(1012, 1011, 1013, 24)),
		}},
		testdb.Handler{Match: matchNewest, Row: []any{testTimestamp(testNow.Add(-time.Hour))}},
	)
	status, header, body := get(t, newTestApp(newTestHandler(db, testNow)), "/api/v1/public/readings", nil)
	if status != fiber.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", status, body)
	}
	if etag := header.Get(fiber.HeaderETag); !strings.HasPrefix(etag, `W/"readings-week-`) {
		t.Fatalf("ETag = %q, want a readings-week validator", etag)
	}

	resp := decodeReadings(t, body)
	if resp.Range != RangeWeek || resp.Resolution != ResolutionDaily || resp.Timezone != "Asia/Dhaka" {
		t.Fatalf("envelope = %+v, want week/daily/Asia/Dhaka", resp)
	}
	if !resp.From.Equal(testNow.AddDate(0, 0, -7)) || !resp.To.Equal(testNow) {
		t.Fatalf("window = [%s, %s), want the last 7 days", resp.From, resp.To)
	}
	if len(resp.Buckets) != 1 {
		t.Fatalf("buckets = %d, want 1", len(resp.Buckets))
	}

	b := resp.Buckets[0]
	assertBucketStat(t, "temperature", b.Temperature, models.PublicBucketStat{Mean: 25, Min: 18, Max: 34, Stations: 2, Samples: 96})
	assertBucketStat(t, "humidity", b.Humidity, models.PublicBucketStat{Mean: 70, Min: 55, Max: 90, Stations: 2, Samples: 96})
	assertBucketStat(t, "pressure", b.Pressure, models.PublicBucketStat{Mean: 1011, Min: 1009, Max: 1013, Stations: 2, Samples: 96})
	if got := b.Start.Format(time.RFC3339); got != "2026-10-10T00:00:00+06:00" {
		t.Fatalf("bucket start = %s, want the local day boundary", got)
	}
	assertNoDeviceIdentifiers(t, body)
}

func assertBucketStat(t *testing.T, name string, got *models.PublicBucketStat, want models.PublicBucketStat) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s = null, want %+v", name, want)
	}
	if *got != want {
		t.Fatalf("%s = %+v, want %+v", name, *got, want)
	}
}

// TestGetReadingsIsolatesMetricsPerBucket: the dead barometer's bucket keeps
// temperature and humidity, pressure comes from the healthy station only, and the
// per-metric counts stay separate.
func TestGetReadingsIsolatesMetricsPerBucket(t *testing.T) {
	dayStart := time.Date(2026, 10, 9, 18, 0, 0, 0, time.UTC)
	db := testdb.New(
		testdb.Handler{Match: matchCountActive, Row: []any{int64(2)}},
		testdb.Handler{Match: matchDaily, Rows: [][]any{
			summaryRow(dayStart, "station-a",
				rowStats(24.4, 19.4, 27.1, 900),
				rowStats(56.2, 44.3, 65.7, 903),
				rowStats(1013.2, 1011.0, 1015.1, 899)),
			summaryRow(dayStart, "station-b",
				rowStats(26.0, 22.0, 30.0, 40),
				rowStats(60.0, 51.0, 71.0, 40),
				rowMissing(40)),
		}},
		testdb.Handler{Match: matchNewest, Row: []any{testTimestamp(testNow.Add(-time.Hour))}},
	)
	status, _, body := get(t, newTestApp(newTestHandler(db, testNow)), "/api/v1/public/readings?range=week", nil)
	if status != fiber.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", status, body)
	}

	buckets := decodeReadings(t, body).Buckets
	if len(buckets) != 1 {
		t.Fatalf("buckets = %d, want 1", len(buckets))
	}
	b := buckets[0]
	if b.Pressure == nil {
		t.Fatal("pressure = null, want the healthy station's pressure")
	}
	if b.Pressure.Mean != 1013.2 || b.Pressure.Stations != 1 || b.Pressure.Samples != 899 || b.Pressure.Rejected != 40 {
		t.Fatalf("pressure = %+v, want 1 station, 899 samples, 40 rejected", b.Pressure)
	}
	if b.Temperature == nil || b.Temperature.Stations != 2 || b.Temperature.Samples != 940 {
		t.Fatalf("temperature = %+v, want both stations and 940 samples", b.Temperature)
	}
	if b.Temperature.Mean != 25.2 {
		t.Fatalf("temperature mean = %v, want 25.2 (mean of 24.4 and 26)", b.Temperature.Mean)
	}
	if b.Humidity == nil || b.Humidity.Stations != 2 || b.Humidity.Samples != 943 || b.Humidity.Rejected != 0 {
		t.Fatalf("humidity = %+v, want both stations, 943 samples, 0 rejected", b.Humidity)
	}
}

// TestGetReadingsPerMetricRejectedCounts: each metric counts only its own drops.
func TestGetReadingsPerMetricRejectedCounts(t *testing.T) {
	dayStart := time.Date(2026, 10, 9, 18, 0, 0, 0, time.UTC)
	db := testdb.New(
		testdb.Handler{Match: matchCountActive, Row: []any{int64(1)}},
		testdb.Handler{Match: matchDaily, Rows: [][]any{
			summaryRow(dayStart, "station-a",
				rowStats(24, 20, 28, 95).rejected(5),
				rowStats(56, 44, 65, 90).rejected(10),
				rowStats(1013, 1011, 1015, 98).rejected(2)),
		}},
		testdb.Handler{Match: matchNewest, Row: []any{testTimestamp(testNow.Add(-time.Hour))}},
	)
	status, _, body := get(t, newTestApp(newTestHandler(db, testNow)), "/api/v1/public/readings?range=week", nil)
	if status != fiber.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", status, body)
	}

	b := decodeReadings(t, body).Buckets[0]
	if b.Temperature.Samples != 95 || b.Temperature.Rejected != 5 {
		t.Fatalf("temperature = %+v, want 95 samples and 5 rejected", b.Temperature)
	}
	if b.Humidity.Samples != 90 || b.Humidity.Rejected != 10 {
		t.Fatalf("humidity = %+v, want 90 samples and 10 rejected", b.Humidity)
	}
	if b.Pressure.Samples != 98 || b.Pressure.Rejected != 2 {
		t.Fatalf("pressure = %+v, want 98 samples and 2 rejected", b.Pressure)
	}
}

// TestGetReadingsOmitsBucketWhenNoMetricIsValid: a bucket where all three metrics
// had nothing plausible is dropped entirely.
func TestGetReadingsOmitsBucketWhenNoMetricIsValid(t *testing.T) {
	dayStart := time.Date(2026, 10, 9, 18, 0, 0, 0, time.UTC)
	db := testdb.New(
		testdb.Handler{Match: matchCountActive, Row: []any{int64(1)}},
		testdb.Handler{Match: matchDaily, Rows: [][]any{
			summaryRow(dayStart, "station-a", rowMissing(7), rowMissing(7), rowMissing(7)),
		}},
		// Readings do exist, they are simply all implausible.
		testdb.Handler{Match: matchObserving, Row: []any{testTimestamp(testNow.AddDate(0, 0, -3))}},
		testdb.Handler{Match: matchNewest, Row: []any{testTimestamp(testNow.Add(-time.Hour))}},
	)
	status, _, body := get(t, newTestApp(newTestHandler(db, testNow)), "/api/v1/public/readings?range=week", nil)
	if status != fiber.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", status, body)
	}
	if !strings.Contains(body, `"buckets":[]`) {
		t.Fatalf("buckets = %s, want an empty list", body)
	}
}

// TestGetReadingsKeepsBucketWithOneMetric: one surviving metric keeps the bucket,
// and the other two are explicit nulls.
func TestGetReadingsKeepsBucketWithOneMetric(t *testing.T) {
	dayStart := time.Date(2026, 10, 9, 18, 0, 0, 0, time.UTC)
	db := testdb.New(
		testdb.Handler{Match: matchCountActive, Row: []any{int64(1)}},
		testdb.Handler{Match: matchDaily, Rows: [][]any{
			summaryRow(dayStart, "station-a", rowMissing(4), rowStats(56.2, 44.3, 65.7, 9), rowMissing(4)),
		}},
		testdb.Handler{Match: matchNewest, Row: []any{testTimestamp(testNow.Add(-time.Hour))}},
	)
	status, _, body := get(t, newTestApp(newTestHandler(db, testNow)), "/api/v1/public/readings?range=week", nil)
	if status != fiber.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", status, body)
	}

	resp := decodeReadings(t, body)
	if len(resp.Buckets) != 1 {
		t.Fatalf("buckets = %d, want 1", len(resp.Buckets))
	}
	if resp.Buckets[0].Humidity == nil || resp.Buckets[0].Humidity.Mean != 56.2 {
		t.Fatalf("humidity = %+v, want the surviving metric", resp.Buckets[0].Humidity)
	}
	var raw struct {
		Buckets []map[string]json.RawMessage `json:"buckets"`
	}
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		t.Fatalf("decode raw buckets: %v", err)
	}
	for _, key := range []string{"temperature", "pressure"} {
		value, present := raw.Buckets[0][key]
		if !present || string(value) != "null" {
			t.Fatalf("%s = %s (present=%v), want an explicit null", key, value, present)
		}
	}
}

func TestGetReadingsDayUsesHourlyBuckets(t *testing.T) {
	hourStart := time.Date(2026, 10, 10, 11, 0, 0, 0, time.UTC)
	db := testdb.New(
		testdb.Handler{Match: matchCountActive, Row: []any{int64(2)}},
		// Only the hourly statement is answered; the daily one stays empty, so a
		// non-empty bucket proves the handler picked the hourly query.
		testdb.Handler{Match: matchHourly, Rows: [][]any{
			summaryRow(hourStart, "station-a",
				rowStats(20, 18, 22, 72), rowStats(60, 55, 65, 72), rowStats(1010, 1009, 1011, 72)),
			summaryRow(hourStart, "station-b",
				rowStats(30, 26, 34, 24), rowStats(80, 70, 90, 24), rowStats(1012, 1011, 1013, 24)),
		}},
		testdb.Handler{Match: matchNewest, Row: []any{testTimestamp(testNow.Add(-time.Minute))}},
	)
	status, _, body := get(t, newTestApp(newTestHandler(db, testNow)), "/api/v1/public/readings?range=day", nil)
	if status != fiber.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", status, body)
	}

	resp := decodeReadings(t, body)
	if resp.Range != RangeDay || resp.Resolution != ResolutionHourly {
		t.Fatalf("envelope = %+v, want day/hourly", resp)
	}
	if !resp.From.Equal(testNow.Add(-24 * time.Hour)) {
		t.Fatalf("from = %s, want 24 hours back", resp.From)
	}
	if len(resp.Buckets) != 1 || resp.Buckets[0].Temperature.Mean != 25 {
		t.Fatalf("buckets = %+v, want one hourly bucket with mean-of-means 25", resp.Buckets)
	}
}

func TestGetReadingsMonthUsesThirtyDayDailyWindow(t *testing.T) {
	db := testdb.New(
		testdb.Handler{Match: matchCountActive, Row: []any{int64(1)}},
		testdb.Handler{Match: matchDaily, Rows: [][]any{}},
		// Readings exist, they are just all older than the window.
		testdb.Handler{Match: matchObserving, Row: []any{testTimestamp(testNow.AddDate(0, 0, -60))}},
		testdb.Handler{Match: matchNewest, Row: []any{nil}},
	)
	status, _, body := get(t, newTestApp(newTestHandler(db, testNow)), "/api/v1/public/readings?range=month", nil)
	if status != fiber.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", status, body)
	}

	resp := decodeReadings(t, body)
	if resp.Range != RangeMonth || resp.Resolution != ResolutionDaily {
		t.Fatalf("envelope = %+v, want month/daily", resp)
	}
	if !resp.From.Equal(testNow.AddDate(0, 0, -30)) {
		t.Fatalf("from = %s, want 30 days back", resp.From)
	}
	if !strings.Contains(body, `"buckets":[]`) {
		t.Fatalf("empty window serialised as %s", body)
	}
}

func TestGetReadingsRejectsInvalidRange(t *testing.T) {
	db := testdb.New()
	status, _, body := get(t, newTestApp(newTestHandler(db, testNow)), "/api/v1/public/readings?range=year", nil)
	if status != fiber.StatusBadRequest {
		t.Fatalf("status = %d, want 400", status)
	}
	assertErrorBody(t, body, fiber.StatusBadRequest)
	if db.Calls() != 0 {
		t.Fatalf("invalid range reached the database (%d calls)", db.Calls())
	}
}

func TestGetReadingsUnavailable(t *testing.T) {
	t.Run("no active stations", func(t *testing.T) {
		db := testdb.New(testdb.Handler{Match: matchCountActive, Row: []any{int64(0)}})
		status, _, body := get(t, newTestApp(newTestHandler(db, testNow)), "/api/v1/public/readings", nil)
		if status != fiber.StatusServiceUnavailable {
			t.Fatalf("status = %d, want 503", status)
		}
		assertErrorBody(t, body, fiber.StatusServiceUnavailable)
	})

	t.Run("no readings yet", func(t *testing.T) {
		db := testdb.New(
			testdb.Handler{Match: matchCountActive, Row: []any{int64(2)}},
			testdb.Handler{Match: matchDaily, Rows: [][]any{}},
			testdb.Handler{Match: matchObserving, Row: []any{nil}},
			testdb.Handler{Match: matchNewest, Row: []any{nil}},
		)
		status, _, body := get(t, newTestApp(newTestHandler(db, testNow)), "/api/v1/public/readings?range=week", nil)
		if status != fiber.StatusServiceUnavailable {
			t.Fatalf("status = %d, want 503", status)
		}
		assertErrorBody(t, body, fiber.StatusServiceUnavailable)
	})
}

func TestGetReadingsInvalidTimezone(t *testing.T) {
	h := NewHandler(database.New(testdb.New()), config.PublicConfig{
		StationTZ:  "Not/ARealZone",
		LiveWindow: time.Minute,
		CacheTTL:   time.Minute,
	})
	status, _, body := get(t, newTestApp(h), "/api/v1/public/readings?range=day", nil)
	if status != fiber.StatusBadRequest {
		t.Fatalf("status = %d, want 400", status)
	}
	assertErrorBody(t, body, fiber.StatusBadRequest)
}
