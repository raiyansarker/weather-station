package middleware

import (
	"crypto/subtle"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/raiyan/weather-station/api/models"
)

// AdminAuth rejects requests that do not present the YAML master password.
func AdminAuth(masterPassword string) fiber.Handler {
	expected := []byte(masterPassword)
	return func(c *fiber.Ctx) error {
		provided := extractAPIKey(c)
		if provided == "" || subtle.ConstantTimeCompare([]byte(provided), expected) != 1 {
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
