package main

import (
	"log"
	"strings"
	"time"

	"github.com/gofiber/contrib/websocket"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"

	"github.com/raiyan/weather-station/api/config"
	"github.com/raiyan/weather-station/api/database"
	"github.com/raiyan/weather-station/api/handlers"
	"github.com/raiyan/weather-station/api/handlers/admin"
	"github.com/raiyan/weather-station/api/hub"
	"github.com/raiyan/weather-station/api/middleware"
	"github.com/raiyan/weather-station/api/ws"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	database.ConnectDB(cfg.Database.URL)
	defer database.Close()

	deviceHub := hub.New()
	wsHandler := &ws.Handler{Queries: database.DBQueries, Hub: deviceHub}
	adminHandler := &admin.Handler{Queries: database.DBQueries, Hub: deviceHub}

	app := fiber.New(fiber.Config{
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			code := fiber.StatusInternalServerError
			if e, ok := err.(*fiber.Error); ok {
				code = e.Code
			}
			return c.Status(code).JSON(fiber.Map{
				"error": err.Error(),
				"code":  code,
			})
		},
	})

	app.Use(cors.New(cors.Config{
		AllowOrigins: strings.Join(cfg.Server.CORS.AllowOrigins, ","),
		AllowMethods: "GET,POST,PUT,PATCH,DELETE,OPTIONS",
		AllowHeaders: "Origin,Content-Type,Accept,Authorization,X-Api-Key",
	}))
	app.Use(logger.New())
	app.Use(recover.New())

	app.Get("/health", handlers.HealthCheck)

	app.Static("/swagger.json", "./docs/swagger.json")
	app.Get("/docs", func(c *fiber.Ctx) error {
		c.Set("Content-Type", "text/html; charset=utf-8")
		return c.SendString(docsHTML)
	})

	app.Use("/ws/devices", func(c *fiber.Ctx) error {
		if websocket.IsWebSocketUpgrade(c) {
			return c.Next()
		}
		return fiber.ErrUpgradeRequired
	})
	app.Get("/ws/devices", websocket.New(wsHandler.Handle))

	adminGroup := app.Group("/api/v1/admin", middleware.AdminAuth(cfg.Admin.MasterPassword))
	adminGroup.Post("/devices", adminHandler.CreateDevice)
	adminGroup.Get("/devices", adminHandler.ListDevices)
	adminGroup.Get("/devices/:id", adminHandler.GetDevice)
	adminGroup.Delete("/devices/:id", adminHandler.DeleteDevice)
	adminGroup.Get("/devices/:id/weather/live", adminHandler.GetLiveWeather)
	adminGroup.Get("/devices/:id/weather/history", adminHandler.GetWeatherHistory)
	adminGroup.Get("/devices/:id/wifi/history", adminHandler.GetWifiHistory)
	adminGroup.Post("/devices/:id/commands", adminHandler.SendCommand)
	adminGroup.Get("/logs", adminHandler.ListLogs)

	// App-level RTT (WS ping/pong), not ICMP — upserts devices.rtt_ms.
	go func() {
		t := time.NewTicker(15 * time.Second)
		defer t.Stop()
		for range t.C {
			deviceHub.ProbeRTT()
		}
	}()

	log.Printf("Server starting on port %s", cfg.Server.Port)
	log.Fatal(app.Listen(":" + cfg.Server.Port))
}

const docsHTML = `<!doctype html>
<html lang="en">
  <head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1, shrink-to-fit=no">
    <title>Weather Station API Docs</title>
    <script src="https://unpkg.com/@stoplight/elements/web-components.min.js"></script>
    <link rel="stylesheet" href="https://unpkg.com/@stoplight/elements/styles.min.css">
    <style>body { height: 100vh; margin: 0; }</style>
  </head>
  <body>
    <elements-api apiDescriptionUrl="/swagger.json" router="hash" layout="sidebar"></elements-api>
  </body>
</html>`
