package main

import (
	"compress/gzip"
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
	"github.com/raiyan/weather-station/api/hub"
	"github.com/raiyan/weather-station/api/internal/testdb"
	"github.com/raiyan/weather-station/api/middleware"
	"github.com/raiyan/weather-station/api/models"
)

// routeTestNow is fixed so the fixture rows stay inside the live window.
var routeTestNow = time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)

func routeTestConfig() *config.Config {
	return &config.Config{
		Admin:  config.AdminConfig{MasterPassword: "master-key"},
		Server: config.ServerConfig{Port: "0", CORS: config.CORSConfig{AllowOrigins: []string{"*"}}},
		Public: config.PublicConfig{
			StationTZ:  config.DefaultStationTZ,
			LiveWindow: config.DefaultLiveWindow,
			CacheTTL:   config.DefaultPublicTTL,
		},
	}
}

// routeTestDB answers the statements the public handlers issue. Device
// identifiers only ever appear in the input rows, never in the payloads, and each
// metric carries its own timestamp so per-metric failures are representable.
func routeTestDB() *testdb.DB {
	stamp := func(at time.Time) pgtype.Timestamptz {
		return pgtype.Timestamptz{Time: at, Valid: true}
	}
	day := time.Date(2026, 10, 9, 18, 0, 0, 0, time.UTC) // 2026-10-10T00:00+06:00
	// Latest-per-device rows: device, temp, temp_at, humidity, humidity_at,
	// pressure, pressure_at. Station B's barometer is dead, so its pressure slot
	// is NULL while its temperature and humidity are fine.
	latest := func(deviceID string, tempAt time.Time, temp float64, humidityAt time.Time, humidity float64, pressureAt any, pressure float64) []any {
		return []any{deviceID, temp, stamp(tempAt), humidity, stamp(humidityAt), pressure, pressureAt}
	}
	// A dead barometer: the lateral finds nothing, so both slots are NULL/0.
	var noTimestamp any
	var noValue float64

	summary := func(start time.Time, deviceID string,
		tMean, tMin, tMax float64, tSamples int64,
		hMean, hMin, hMax float64, hSamples int64,
		pMean, pMin, pMax float64, pSamples int64) []any {
		return []any{
			stamp(start), deviceID,
			tMean, tMin, tMax, tSamples, int64(0),
			hMean, hMin, hMax, hSamples, int64(0),
			pMean, pMin, pMax, pSamples, int64(0),
		}
	}

	return testdb.New(
		testdb.Handler{Match: "count(*)::bigint FROM devices", Row: []any{int64(2)}},
		testdb.Handler{Match: "min(recorded_at)", Row: []any{stamp(routeTestNow.AddDate(0, 0, -30))}},
		testdb.Handler{Match: "LEFT JOIN LATERAL", Rows: [][]any{
			latest("01A", routeTestNow.Add(-5*time.Minute), 28.2, routeTestNow.Add(-5*time.Minute), 66.0,
				stamp(routeTestNow.Add(-5*time.Minute)), 1010.8),
			latest("01B", routeTestNow.Add(-8*time.Minute), 29.0, routeTestNow.Add(-8*time.Minute), 71.2,
				noTimestamp, noValue),
		}},
		testdb.Handler{Match: "date_trunc('day'", Rows: [][]any{
			summary(day.AddDate(0, 0, -1), "01A", 20, 18, 22, 72, 60, 55, 65, 72, 1010, 1009, 1011, 72),
			summary(day.AddDate(0, 0, -1), "01B", 30, 26, 34, 24, 80, 70, 90, 24, 0, 0, 0, 0),
			summary(day, "01A", 21, 19, 23, 70, 61, 56, 66, 70, 1011, 1010, 1012, 70),
			summary(day, "01B", 31, 27, 35, 23, 81, 71, 91, 23, 0, 0, 0, 0),
		}},
		testdb.Handler{Match: "max(r.recorded_at)", Row: []any{stamp(routeTestNow.Add(-5 * time.Minute))}},
	)
}

func newRouteTestApp(t *testing.T) *fiber.App {
	t.Helper()
	app, _ := buildApp(routeTestConfig(), database.New(routeTestDB()), hub.New())
	return app
}

func request(t *testing.T, app *fiber.App, method, path string, headers map[string]string) (*http.Response, []byte) {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close() //nolint:errcheck
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp, body
}

// TestPublicGroupIsUnauthenticatedWhileAdminGroupIsNot is the boundary test:
// the public routes answer without a key, the admin routes still refuse.
func TestPublicGroupIsUnauthenticatedWhileAdminGroupIsNot(t *testing.T) {
	app := newRouteTestApp(t)

	resp, body := request(t, app, http.MethodGet, "/api/v1/admin/devices", nil)
	if resp.StatusCode != fiber.StatusUnauthorized {
		t.Fatalf("admin status = %d, want 401 (body %s)", resp.StatusCode, body)
	}
	var adminErr models.ErrorResponse
	if err := json.Unmarshal(body, &adminErr); err != nil {
		t.Fatalf("admin error body: %v (body %s)", err, body)
	}
	if adminErr.Code != fiber.StatusUnauthorized {
		t.Fatalf("admin error code = %d, want 401", adminErr.Code)
	}

	for _, path := range []string{"/api/v1/public/current", "/api/v1/public/readings"} {
		resp, body := request(t, app, http.MethodGet, path, nil)
		if resp.StatusCode == fiber.StatusUnauthorized {
			t.Fatalf("%s answered 401: the public group must not require a key", path)
		}
		if resp.StatusCode != fiber.StatusOK {
			t.Fatalf("%s status = %d, want 200 (body %s)", path, resp.StatusCode, body)
		}
		if strings.Contains(string(body), "device_id") {
			t.Fatalf("%s exposes a device identifier: %s", path, body)
		}
	}
}

func TestPublicGroupIsGetOnly(t *testing.T) {
	app := newRouteTestApp(t)
	resp, _ := request(t, app, http.MethodPost, "/api/v1/public/current", nil)
	if resp.StatusCode != fiber.StatusMethodNotAllowed {
		t.Fatalf("POST /api/v1/public/current = %d, want 405", resp.StatusCode)
	}
}

func TestPublicGroupInheritsCORS(t *testing.T) {
	app := newRouteTestApp(t)

	resp, _ := request(t, app, http.MethodGet, "/api/v1/public/current", map[string]string{
		fiber.HeaderOrigin: "https://viewer.example",
	})
	if got := resp.Header.Get(fiber.HeaderAccessControlAllowOrigin); got == "" {
		t.Fatal("plain GET lost the Access-Control-Allow-Origin header")
	}

	preflight, _ := request(t, app, http.MethodOptions, "/api/v1/public/current", map[string]string{
		fiber.HeaderOrigin:                      "https://viewer.example",
		fiber.HeaderAccessControlRequestMethod:  http.MethodGet,
		fiber.HeaderAccessControlRequestHeaders: "content-type",
	})
	if preflight.StatusCode != fiber.StatusNoContent {
		t.Fatalf("preflight status = %d, want 204", preflight.StatusCode)
	}
	if got := preflight.Header.Get(fiber.HeaderAccessControlAllowOrigin); got == "" {
		t.Fatal("preflight is missing Access-Control-Allow-Origin")
	}
	if methods := preflight.Header.Get(fiber.HeaderAccessControlAllowMethods); !strings.Contains(methods, http.MethodGet) {
		t.Fatalf("preflight allow-methods = %q, want GET", methods)
	}
}

func TestPublicReadingsIsGzipped(t *testing.T) {
	app := newRouteTestApp(t)
	resp, body := request(t, app, http.MethodGet, "/api/v1/public/readings?range=week", map[string]string{
		fiber.HeaderAcceptEncoding: "gzip",
	})
	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", resp.StatusCode, body)
	}
	if got := resp.Header.Get(fiber.HeaderContentEncoding); got != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got)
	}

	reader, err := gzip.NewReader(strings.NewReader(string(body)))
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	defer reader.Close() //nolint:errcheck
	plain, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("gunzip: %v", err)
	}
	var payload models.PublicReadingsResponse
	if err := json.Unmarshal(plain, &payload); err != nil {
		t.Fatalf("gunzipped body is not JSON: %v (%s)", err, plain)
	}
	if payload.Range != "week" || len(payload.Buckets) != 2 {
		t.Fatalf("payload = %+v, want the week window with 2 buckets", payload)
	}
}

func TestPublicGroupIsRateLimited(t *testing.T) {
	app := newRouteTestApp(t)
	var last *http.Response
	for i := 0; i < middleware.PublicRateLimitMax+1; i++ {
		resp, _ := request(t, app, http.MethodGet, "/api/v1/public/current", nil)
		last = resp
	}
	if last.StatusCode != fiber.StatusTooManyRequests {
		t.Fatalf("request after the limit = %d, want 429", last.StatusCode)
	}
}
