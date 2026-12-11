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
// identifiers only ever appear in the input rows, never in the payloads.
func routeTestDB() *testdb.DB {
	stamp := func(at time.Time) pgtype.Timestamptz {
		return pgtype.Timestamptz{Time: at, Valid: true}
	}
	day := time.Date(2026, 10, 9, 18, 0, 0, 0, time.UTC) // 2026-10-10T00:00+06:00
	return testdb.New(
		testdb.Handler{Match: "count(*)::bigint FROM devices", Row: []any{int64(2)}},
		testdb.Handler{Match: "min(recorded_at)", Row: []any{stamp(routeTestNow.AddDate(0, 0, -30))}},
		testdb.Handler{Match: "DISTINCT ON", Rows: [][]any{
			{"01A", stamp(routeTestNow.Add(-5 * time.Minute)), 28.2, 66.0, 1010.8},
			{"01B", stamp(routeTestNow.Add(-8 * time.Minute)), 29.0, 71.2, 1012.0},
		}},
		testdb.Handler{Match: "date_trunc('day'", Rows: [][]any{
			{stamp(day.AddDate(0, 0, -1)), "01A", 20.0, 18.0, 22.0, 60.0, 55.0, 65.0, 1010.0, 1009.0, 1011.0, int64(72), int64(2)},
			{stamp(day.AddDate(0, 0, -1)), "01B", 30.0, 26.0, 34.0, 80.0, 70.0, 90.0, 1012.0, 1011.0, 1013.0, int64(24), int64(0)},
			{stamp(day), "01A", 21.0, 19.0, 23.0, 61.0, 56.0, 66.0, 1011.0, 1010.0, 1012.0, int64(70), int64(0)},
			{stamp(day), "01B", 31.0, 27.0, 35.0, 81.0, 71.0, 91.0, 1013.0, 1012.0, 1014.0, int64(23), int64(1)},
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
