package middleware

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/raiyan/weather-station/api/models"
)

func limiterTestApp(max int, window time.Duration) *fiber.App {
	app := fiber.New()
	app.Use(newFixedWindowLimiter(max, window))
	app.Get("/x", func(c *fiber.Ctx) error { return c.SendString("ok") })
	return app
}

func limiterStatus(t *testing.T, app *fiber.App) (int, http.Header, string) {
	t.Helper()
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/x", nil))
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	defer resp.Body.Close() //nolint:errcheck
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp.StatusCode, resp.Header, string(body)
}

func TestFixedWindowLimiterBlocksAfterMax(t *testing.T) {
	app := limiterTestApp(2, time.Minute)

	for i := 0; i < 2; i++ {
		if status, _, _ := limiterStatus(t, app); status != fiber.StatusOK {
			t.Fatalf("request %d = %d, want 200", i+1, status)
		}
	}

	status, header, body := limiterStatus(t, app)
	if status != fiber.StatusTooManyRequests {
		t.Fatalf("third request = %d, want 429", status)
	}
	if header.Get(fiber.HeaderRetryAfter) == "" {
		t.Fatal("429 is missing Retry-After")
	}
	var resp models.ErrorResponse
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatalf("error body: %v (%s)", err, body)
	}
	if resp.Code != fiber.StatusTooManyRequests || resp.Error == "" {
		t.Fatalf("error body = %+v, want code 429 and a message", resp)
	}
}

func TestFixedWindowLimiterResetsAfterWindow(t *testing.T) {
	app := limiterTestApp(1, time.Millisecond)

	if status, _, _ := limiterStatus(t, app); status != fiber.StatusOK {
		t.Fatalf("first request = %d, want 200", status)
	}
	if status, _, _ := limiterStatus(t, app); status != fiber.StatusTooManyRequests {
		t.Fatalf("second request = %d, want 429", status)
	}
	time.Sleep(5 * time.Millisecond)
	if status, _, _ := limiterStatus(t, app); status != fiber.StatusOK {
		t.Fatalf("request after the window = %d, want 200", status)
	}
}
