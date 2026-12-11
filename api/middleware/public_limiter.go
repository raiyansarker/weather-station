package middleware

import (
	"strconv"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/raiyan/weather-station/api/models"
)

// Public group rate limit. Generous enough that a display page refreshing every
// few seconds never trips it, tight enough that a scraper cannot turn the public
// group into a load test on the database.
const (
	PublicRateLimitMax        = 120
	PublicRateLimitExpiration = time.Minute
)

// PublicLimiter bounds the per-IP request rate on /api/v1/public.
func PublicLimiter() fiber.Handler {
	return newFixedWindowLimiter(PublicRateLimitMax, PublicRateLimitExpiration)
}

// fixedWindow is one client's counter for the current window.
type fixedWindow struct {
	start time.Time
	count int
}

// newFixedWindowLimiter is a minimal fixed-window limiter kept in process memory.
// Fiber's limiter middleware would pull in another module for its storage
// encoding, and the counter has to be in memory anyway: like the device hub, it
// assumes a single API instance.
func newFixedWindowLimiter(max int, window time.Duration) fiber.Handler {
	var (
		mu        sync.Mutex
		hits      = make(map[string]fixedWindow)
		lastSweep = time.Now()
	)
	return func(c *fiber.Ctx) error {
		now := time.Now()
		key := c.IP()

		mu.Lock()
		entry, seen := hits[key]
		if !seen || now.Sub(entry.start) >= window {
			entry = fixedWindow{start: now}
		}
		entry.count++
		hits[key] = entry
		blocked := entry.count > max

		// Keep the map bounded: drop clients whose window has rolled over. This
		// runs at most once per window and never drops the caller's fresh entry.
		if now.Sub(lastSweep) >= window {
			for ip, e := range hits {
				if now.Sub(e.start) >= window {
					delete(hits, ip)
				}
			}
			lastSweep = now
		}
		mu.Unlock()

		if blocked {
			c.Set(fiber.HeaderRetryAfter, strconv.Itoa(int(window.Seconds())))
			return c.Status(fiber.StatusTooManyRequests).JSON(models.ErrorResponse{
				Error: "Rate limit exceeded",
				Code:  fiber.StatusTooManyRequests,
			})
		}
		return c.Next()
	}
}
