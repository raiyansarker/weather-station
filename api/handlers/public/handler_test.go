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
	matchLatest      = "DISTINCT ON"
	matchHourly      = "date_trunc('hour'"
	matchDaily       = "date_trunc('day'"
	matchNewest      = "max(r.recorded_at)"
)

func testTimestamp(at time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: at, Valid: true}
}

// latestRow is shaped like database.GetLatestReadingsPerActiveDeviceRow.
func latestRow(deviceID string, at time.Time, temperature, humidity, pressure float64) []any {
	return []any{deviceID, testTimestamp(at), temperature, humidity, pressure}
}

// summaryRow is shaped like database.GetHourlyStationSummariesRow and
// database.GetDailyStationSummariesRow.
func summaryRow(start time.Time, deviceID string, temperature, humidity, pressure stationStat, samples, rejected int64) []any {
	return []any{
		testTimestamp(start), deviceID,
		temperature.Mean, temperature.Min, temperature.Max,
		humidity.Mean, humidity.Min, humidity.Max,
		pressure.Mean, pressure.Min, pressure.Max,
		samples, rejected,
	}
}

func newTestHandler(db *testdb.DB, now time.Time) *Handler {
	h := NewHandler(database.New(db), config.PublicConfig{
		StationTZ:  "Asia/Dhaka",
		LiveWindow: 90 * time.Minute,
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

func TestGetCurrentAggregatesOneValuePerStation(t *testing.T) {
	db := testdb.New(
		testdb.Handler{Match: matchCountActive, Row: []any{int64(3)}},
		testdb.Handler{Match: matchObserving, Row: []any{testTimestamp(testNow.AddDate(-1, 0, 0))}},
		testdb.Handler{Match: matchLatest, Rows: [][]any{
			latestRow("station-a", testNow.Add(-10*time.Minute), 28.2, 66.0, 1010.8),
			latestRow("station-b", testNow.Add(-5*time.Minute), 29.0, 71.2, 1012.0),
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
	if resp.Network.Name != networkName || resp.Network.CadenceMinutes != 60 {
		t.Fatalf("network = %+v, want the fixed network identity", resp.Network)
	}
	if resp.Network.Stations != 3 || resp.Network.StationsReporting != 2 {
		t.Fatalf("stations = %d/%d, want 3 active and 2 reporting", resp.Network.Stations, resp.Network.StationsReporting)
	}
	if len(resp.Network.Sensors) != 2 || resp.Network.Sensors[0] != "AHT20" || resp.Network.Sensors[1] != "BMP280" {
		t.Fatalf("sensors = %v, want [AHT20 BMP280]", resp.Network.Sensors)
	}
	if resp.Network.Timezone != "Asia/Dhaka" {
		t.Fatalf("timezone = %q, want Asia/Dhaka", resp.Network.Timezone)
	}
	if resp.Current.Stations != 2 || resp.Stale {
		t.Fatalf("current.stations = %d, stale = %v, want 2 and false", resp.Current.Stations, resp.Stale)
	}
	if resp.Current.RecordedAt == nil || !resp.Current.RecordedAt.Equal(testNow.Add(-5*time.Minute)) {
		t.Fatalf("recorded_at = %v, want the newest reading time", resp.Current.RecordedAt)
	}
	if want := (models.PublicStat{Mean: 28.6, Min: 28.2, Max: 29.0}); *resp.Current.TemperatureC != want {
		t.Errorf("temperature = %+v, want %+v", *resp.Current.TemperatureC, want)
	}
	if want := (models.PublicStat{Mean: 68.6, Min: 66.0, Max: 71.2}); *resp.Current.RelativeHumidityPct != want {
		t.Errorf("humidity = %+v, want %+v", *resp.Current.RelativeHumidityPct, want)
	}
	if want := (models.PublicStat{Mean: 1011.4, Min: 1010.8, Max: 1012.0}); *resp.Current.PressureHpa != want {
		t.Errorf("pressure = %+v, want %+v", *resp.Current.PressureHpa, want)
	}
	if resp.ObservingSince == nil || !resp.ObservingSince.Equal(testNow.AddDate(-1, 0, 0)) {
		t.Fatalf("observing_since = %v, want the oldest reading", resp.ObservingSince)
	}
	assertNoDeviceIdentifiers(t, body)
}

func TestGetCurrentDropsStationsOutsideLiveWindow(t *testing.T) {
	db := testdb.New(
		testdb.Handler{Match: matchCountActive, Row: []any{int64(3)}},
		testdb.Handler{Match: matchObserving, Row: []any{testTimestamp(testNow.Add(-48 * time.Hour))}},
		testdb.Handler{Match: matchLatest, Rows: [][]any{
			latestRow("station-a", testNow.Add(-10*time.Minute), 28.2, 66.0, 1010.8),
			// Two hours old: past the 90 minute live window.
			latestRow("station-b", testNow.Add(-2*time.Hour), 29.0, 71.2, 1012.0),
		}},
	)
	status, _, body := get(t, newTestApp(newTestHandler(db, testNow)), "/api/v1/public/current", nil)
	if status != fiber.StatusOK {
		t.Fatalf("status = %d, want 200", status)
	}

	resp := decodeCurrent(t, body)
	if resp.Network.StationsReporting != 1 || resp.Current.Stations != 1 {
		t.Fatalf("reporting = %d/%d, want only the station inside the window", resp.Network.StationsReporting, resp.Current.Stations)
	}
	if resp.Stale {
		t.Fatal("stale = true, want false while one station reports")
	}
	if want := (models.PublicStat{Mean: 28.2, Min: 28.2, Max: 28.2}); *resp.Current.TemperatureC != want {
		t.Fatalf("temperature = %+v, want only the reporting station's value", *resp.Current.TemperatureC)
	}
}

func TestGetCurrentMarksStaleWhenNobodyReports(t *testing.T) {
	db := testdb.New(
		testdb.Handler{Match: matchCountActive, Row: []any{int64(2)}},
		testdb.Handler{Match: matchObserving, Row: []any{testTimestamp(testNow.Add(-72 * time.Hour))}},
		testdb.Handler{Match: matchLatest, Rows: [][]any{
			latestRow("station-a", testNow.Add(-5*time.Hour), 28.2, 66.0, 1010.8),
		}},
	)
	status, _, body := get(t, newTestApp(newTestHandler(db, testNow)), "/api/v1/public/current", nil)
	if status != fiber.StatusOK {
		t.Fatalf("status = %d, want 200", status)
	}

	resp := decodeCurrent(t, body)
	if !resp.Stale || resp.Current.Stations != 0 {
		t.Fatalf("stale = %v, stations = %d, want a stale empty snapshot", resp.Stale, resp.Current.Stations)
	}
	// A stale snapshot must not invent zeroes for the measurements.
	var raw struct {
		Current map[string]json.RawMessage `json:"current"`
	}
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		t.Fatalf("decode raw: %v", err)
	}
	for _, key := range []string{"recorded_at", "temperature_c", "relative_humidity_pct", "pressure_hpa"} {
		if _, present := raw.Current[key]; present {
			t.Fatalf("stale payload still carries %q: %s", key, body)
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

// TestGetCurrentReadsTheDatabaseEveryTime is the contract behind "always
// latest": no in-process copy may answer a request, so the second call must hit
// the queries again rather than return what the first one built.
func TestGetCurrentReadsTheDatabaseEveryTime(t *testing.T) {
	db := testdb.New(
		testdb.Handler{Match: matchCountActive, Row: []any{int64(2)}},
		testdb.Handler{Match: matchObserving, Row: []any{testTimestamp(testNow.Add(-24 * time.Hour))}},
		testdb.Handler{Match: matchLatest, Rows: [][]any{
			latestRow("station-a", testNow.Add(-10*time.Minute), 28.2, 66.0, 1010.8),
		}},
	)
	app := newTestApp(newTestHandler(db, testNow))

	status, _, _ := get(t, app, "/api/v1/public/current", nil)
	if status != fiber.StatusOK {
		t.Fatalf("first status = %d, want 200", status)
	}
	afterFirst := db.Calls()

	status, header, _ := get(t, app, "/api/v1/public/current", nil)
	if status != fiber.StatusOK {
		t.Fatalf("second status = %d, want 200", status)
	}
	if db.Calls() <= afterFirst {
		t.Fatalf("second request issued no queries (%d -> %d): a cache answered it", afterFirst, db.Calls())
	}
	if got := header.Get(fiber.HeaderCacheControl); got != "no-cache" {
		t.Fatalf("Cache-Control = %q, want %q so viewers revalidate", got, "no-cache")
	}
}

// TestGetCurrentRevalidatesAgainstFreshData keeps the conditional GET: the 304
// is decided by what the database holds now, not by a stored copy.
func TestGetCurrentRevalidatesAgainstFreshData(t *testing.T) {
	db := testdb.New(
		testdb.Handler{Match: matchCountActive, Row: []any{int64(2)}},
		testdb.Handler{Match: matchObserving, Row: []any{testTimestamp(testNow.Add(-24 * time.Hour))}},
		testdb.Handler{Match: matchLatest, Rows: [][]any{
			latestRow("station-a", testNow.Add(-10*time.Minute), 28.2, 66.0, 1010.8),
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
	// The validator is computed from a fresh read, so the queries must run.
	if db.Calls() <= queriesAfterFirst {
		t.Fatalf("revalidation issued no queries: the 304 came from a cache, not the database")
	}
}

func TestGetCurrentInvalidTimezone(t *testing.T) {
	h := NewHandler(database.New(testdb.New()), config.PublicConfig{
		StationTZ:  "Not/ARealZone",
		LiveWindow: time.Minute,
	})
	status, _, body := get(t, newTestApp(h), "/api/v1/public/current", nil)
	if status != fiber.StatusBadRequest {
		t.Fatalf("status = %d, want 400", status)
	}
	assertErrorBody(t, body, fiber.StatusBadRequest)
}

func TestGetReadingsTwoStageMean(t *testing.T) {
	// 2026-10-10T00:00+06:00, i.e. the local day boundary in Dhaka.
	dayStart := time.Date(2026, 10, 9, 18, 0, 0, 0, time.UTC)
	db := testdb.New(
		testdb.Handler{Match: matchCountActive, Row: []any{int64(3)}},
		testdb.Handler{Match: matchDaily, Rows: [][]any{
			summaryRow(dayStart, "station-a",
				stationStat{Mean: 20, Min: 18, Max: 22},
				stationStat{Mean: 60, Min: 55, Max: 65},
				stationStat{Mean: 1010, Min: 1009, Max: 1011}, 72, 0),
			summaryRow(dayStart, "station-b",
				stationStat{Mean: 30, Min: 26, Max: 34},
				stationStat{Mean: 80, Min: 70, Max: 90},
				stationStat{Mean: 1012, Min: 1011, Max: 1013}, 24, 0),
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
	if b.Stations != 2 || b.Samples != 96 {
		t.Fatalf("stations/samples = %d/%d, want 2/96", b.Stations, b.Samples)
	}
	// 25 is the mean of the two station means; 22.5 would be the row mean.
	if b.Temperature.Mean != 25 || b.Temperature.Min != 18 || b.Temperature.Max != 34 {
		t.Fatalf("temperature = %+v, want mean of station means 25 with raw extremes 18/34", b.Temperature)
	}
	if b.Humidity.Mean != 70 || b.Humidity.Min != 55 || b.Humidity.Max != 90 {
		t.Fatalf("humidity = %+v, want mean 70 min 55 max 90", b.Humidity)
	}
	if b.Pressure.Mean != 1011 || b.Pressure.Min != 1009 || b.Pressure.Max != 1013 {
		t.Fatalf("pressure = %+v, want mean 1011 min 1009 max 1013", b.Pressure)
	}
	if got := b.Start.Format(time.RFC3339); got != "2026-10-10T00:00:00+06:00" {
		t.Fatalf("bucket start = %s, want the local day boundary", got)
	}
	assertNoDeviceIdentifiers(t, body)
}

func TestGetReadingsDayUsesHourlyBuckets(t *testing.T) {
	hourStart := time.Date(2026, 10, 10, 11, 0, 0, 0, time.UTC)
	db := testdb.New(
		testdb.Handler{Match: matchCountActive, Row: []any{int64(2)}},
		// Only the hourly statement is answered; the daily one stays empty, so a
		// non-empty bucket proves the handler picked the hourly query.
		testdb.Handler{Match: matchHourly, Rows: [][]any{
			summaryRow(hourStart, "station-a",
				stationStat{Mean: 20, Min: 18, Max: 22},
				stationStat{Mean: 60, Min: 55, Max: 65},
				stationStat{Mean: 1010, Min: 1009, Max: 1011}, 72, 0),
			summaryRow(hourStart, "station-b",
				stationStat{Mean: 30, Min: 26, Max: 34},
				stationStat{Mean: 80, Min: 70, Max: 90},
				stationStat{Mean: 1012, Min: 1011, Max: 1013}, 24, 0),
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
	// No buckets still means an empty array, never null.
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
	})
	status, _, body := get(t, newTestApp(h), "/api/v1/public/readings?range=day", nil)
	if status != fiber.StatusBadRequest {
		t.Fatalf("status = %d, want 400", status)
	}
	assertErrorBody(t, body, fiber.StatusBadRequest)
}

// TestGetReadingsReportsRejectedReadings pins the wiring of the two counters:
// readings dropped as implausible land in rejected, and samples only counts what
// was aggregated, so samples+rejected is the raw reading count of the bucket.
func TestGetReadingsReportsRejectedReadings(t *testing.T) {
	dayStart := time.Date(2026, 10, 9, 18, 0, 0, 0, time.UTC)
	db := testdb.New(
		testdb.Handler{Match: matchCountActive, Row: []any{int64(2)}},
		testdb.Handler{Match: matchDaily, Rows: [][]any{
			// Station A dropped two read-failure frames before aggregating.
			summaryRow(dayStart, "station-a",
				stationStat{Mean: 20, Min: 18, Max: 22},
				stationStat{Mean: 60, Min: 55, Max: 65},
				stationStat{Mean: 1010, Min: 1009, Max: 1011}, 70, 2),
			summaryRow(dayStart, "station-b",
				stationStat{Mean: 30, Min: 26, Max: 34},
				stationStat{Mean: 80, Min: 70, Max: 90},
				stationStat{Mean: 1012, Min: 1011, Max: 1013}, 24, 0),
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
	if b.Samples != 94 || b.Rejected != 2 {
		t.Fatalf("samples/rejected = %d/%d, want 94/2", b.Samples, b.Rejected)
	}
	if b.Stations != 2 || b.Temperature.Mean != 25 {
		t.Fatalf("bucket = %+v, want 2 stations and mean-of-means 25", b)
	}
}

// TestGetReadingsOmitsStationWithOnlyInvalidReadings covers the SQL HAVING: a
// station whose whole bucket is implausible returns no row, so it is not counted
// in stations even though more devices are active.
func TestGetReadingsOmitsStationWithOnlyInvalidReadings(t *testing.T) {
	dayStart := time.Date(2026, 10, 9, 18, 0, 0, 0, time.UTC)
	db := testdb.New(
		// Three active devices, but the third had nothing valid in the bucket and
		// therefore produced no station row at all.
		testdb.Handler{Match: matchCountActive, Row: []any{int64(3)}},
		testdb.Handler{Match: matchDaily, Rows: [][]any{
			summaryRow(dayStart, "station-a",
				stationStat{Mean: 20, Min: 18, Max: 22},
				stationStat{Mean: 60, Min: 55, Max: 65},
				stationStat{Mean: 1010, Min: 1009, Max: 1011}, 70, 1),
			summaryRow(dayStart, "station-b",
				stationStat{Mean: 30, Min: 26, Max: 34},
				stationStat{Mean: 80, Min: 70, Max: 90},
				stationStat{Mean: 1012, Min: 1011, Max: 1013}, 24, 0),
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
	if buckets[0].Stations != 2 {
		t.Fatalf("stations = %d, want 2 of the 3 active devices", buckets[0].Stations)
	}
	if buckets[0].Samples != 94 || buckets[0].Rejected != 1 {
		t.Fatalf("samples/rejected = %d/%d, want 94/1", buckets[0].Samples, buckets[0].Rejected)
	}
}

// TestGetCurrentSkipsStationWhoseNewestReadingIsSentinel: a -50 °C / 0 % frame
// must not headline /current nor count as a reporting station.
func TestGetCurrentSkipsStationWhoseNewestReadingIsSentinel(t *testing.T) {
	db := testdb.New(
		testdb.Handler{Match: matchCountActive, Row: []any{int64(2)}},
		testdb.Handler{Match: matchObserving, Row: []any{testTimestamp(testNow.Add(-24 * time.Hour))}},
		testdb.Handler{Match: matchLatest, Rows: [][]any{
			latestRow("station-a", testNow.Add(-10*time.Minute), 28.2, 66.0, 1010.8),
			// A read-failure frame as the station's newest row.
			latestRow("station-b", testNow.Add(-2*time.Minute), -50, 0, 1010.8),
		}},
	)
	status, _, body := get(t, newTestApp(newTestHandler(db, testNow)), "/api/v1/public/current", nil)
	if status != fiber.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", status, body)
	}

	resp := decodeCurrent(t, body)
	if resp.Network.StationsReporting != 1 || resp.Current.Stations != 1 || resp.Stale {
		t.Fatalf("reporting = %d, stale = %v, want exactly one reporting station",
			resp.Network.StationsReporting, resp.Stale)
	}
	if want := (models.PublicStat{Mean: 28.2, Min: 28.2, Max: 28.2}); *resp.Current.TemperatureC != want {
		t.Fatalf("temperature = %+v, want only the plausible station's value", *resp.Current.TemperatureC)
	}
	if want := (models.PublicStat{Mean: 66, Min: 66, Max: 66}); *resp.Current.RelativeHumidityPct != want {
		t.Fatalf("humidity = %+v, want no 0 %% in the aggregate", *resp.Current.RelativeHumidityPct)
	}
	if !resp.Current.RecordedAt.Equal(testNow.Add(-10 * time.Minute)) {
		t.Fatalf("recorded_at = %s, want the surviving station's reading time", resp.Current.RecordedAt)
	}
}

// TestGetCurrentStaleWhenOnlySentinelsAreLive: with nothing but implausible live
// readings there is no valid snapshot, so the payload is stale and carries no
// measurement fields at all.
func TestGetCurrentStaleWhenOnlySentinelsAreLive(t *testing.T) {
	db := testdb.New(
		testdb.Handler{Match: matchCountActive, Row: []any{int64(2)}},
		testdb.Handler{Match: matchObserving, Row: []any{testTimestamp(testNow.Add(-24 * time.Hour))}},
		testdb.Handler{Match: matchLatest, Rows: [][]any{
			latestRow("station-a", testNow.Add(-time.Minute), -50, 0, 1010.8),
			latestRow("station-b", testNow.Add(-3*time.Minute), 25, 60, 619.8),
		}},
	)
	status, _, body := get(t, newTestApp(newTestHandler(db, testNow)), "/api/v1/public/current", nil)
	if status != fiber.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", status, body)
	}

	resp := decodeCurrent(t, body)
	if !resp.Stale || resp.Current.Stations != 0 || resp.Network.StationsReporting != 0 {
		t.Fatalf("stale = %v, stations = %d/%d, want a stale empty snapshot",
			resp.Stale, resp.Current.Stations, resp.Network.StationsReporting)
	}
	var raw struct {
		Current map[string]json.RawMessage `json:"current"`
	}
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		t.Fatalf("decode raw: %v", err)
	}
	for _, key := range []string{"recorded_at", "temperature_c", "relative_humidity_pct", "pressure_hpa"} {
		if _, present := raw.Current[key]; present {
			t.Fatalf("stale payload still carries %q: %s", key, body)
		}
	}
}
