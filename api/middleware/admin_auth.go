package middleware

import (
	"crypto/subtle"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/raiyan/weather-station/api/database"
	"github.com/raiyan/weather-station/api/fleetlog"
	"github.com/raiyan/weather-station/api/models"
)

// AdminAuth rejects requests that do not present the YAML master password.
func AdminAuth(masterPassword string, queries *database.Queries) fiber.Handler {
	expected := []byte(masterPassword)
	return func(c *fiber.Ctx) error {
		provided := extractAPIKey(c)
		if provided == "" || subtle.ConstantTimeCompare([]byte(provided), expected) != 1 {
			fleetlog.Entry(c.Context(), queries, "error", "auth",
				"Admin authentication failed from "+c.IP(), nil, map[string]any{
					"method": c.Method(),
					"path":   c.Path(),
				})
			return c.Status(fiber.StatusUnauthorized).JSON(models.ErrorResponse{
				Error: "Missing or invalid credentials",
				Code:  fiber.StatusUnauthorized,
			})
		}
		return c.Next()
	}
}

func extractAPIKey(c *fiber.Ctx) string {
	if key := c.Get("X-Api-Key"); key != "" {
		return key
	}
	auth := c.Get("Authorization")
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return ""
}
