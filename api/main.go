package main

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/gofiber/contrib/websocket"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/compress"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"

	"github.com/raiyan/weather-station/api/config"
	"github.com/raiyan/weather-station/api/database"
	"github.com/raiyan/weather-station/api/handlers"
	"github.com/raiyan/weather-station/api/handlers/admin"
	"github.com/raiyan/weather-station/api/handlers/public"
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
	app, adminHandler := buildApp(cfg, database.DBQueries, deviceHub)

	// App-level RTT (WS ping/pong), not ICMP — upserts devices.rtt_ms.
	// The same tick drops sessions that stopped answering, so a device that
	// loses power without closing its socket is reported offline within
	// StaleAfter instead of waiting for TCP to give up.
	go func() {
		t := time.NewTicker(15 * time.Second)
		defer t.Stop()
		for range t.C {
			if n := deviceHub.ReapStale(); n > 0 {
				log.Printf("hub: reaped %d stale session(s)", n)
			}
			deviceHub.ProbeRTT()
		}
	}()

	// Raise offline alerts for devices that stopped checking in.
	go func() {
		t := time.NewTicker(60 * time.Second)
		defer t.Stop()
		for range t.C {
			adminHandler.SweepOfflineAlerts(3 * time.Minute)
		}
	}()

	go func() {
		retain := 30 * 24 * time.Hour
		// Alerts outlive samples: a resolved incident is still useful history,
		// and an alert nobody acknowledged in three months is noise.
		retainResolvedAlerts := 30 * 24 * time.Hour
		retainOpenAlerts := 90 * 24 * time.Hour
		run := func() {
			now := time.Now()
			cutoff := now.Add(-retain)
			ctx := context.Background()
			if n, err := database.DBQueries.DeleteOldDeviceLogs(ctx, pgtype.Timestamptz{Time: cutoff, Valid: true}); err == nil && n > 0 {
				log.Printf("retention: deleted %d old device logs", n)
			}
			if n, err := database.DBQueries.DeleteOldBeacons(ctx, pgtype.Timestamptz{Time: cutoff, Valid: true}); err == nil && n > 0 {
				log.Printf("retention: deleted %d old beacons", n)
			}
			if n, err := database.DBQueries.DeleteOldPings(ctx, pgtype.Timestamptz{Time: cutoff, Valid: true}); err == nil && n > 0 {
				log.Printf("retention: deleted %d old pings", n)
			}
			resolvedCutoff := pgtype.Timestamptz{Time: now.Add(-retainResolvedAlerts), Valid: true}
			if n, err := database.DBQueries.DeleteOldAcknowledgedAlerts(ctx, resolvedCutoff); err == nil && n > 0 {
				log.Printf("retention: deleted %d acknowledged alerts", n)
			}
			openCutoff := pgtype.Timestamptz{Time: now.Add(-retainOpenAlerts), Valid: true}
			if n, err := database.DBQueries.DeleteOldOpenAlerts(ctx, openCutoff); err == nil && n > 0 {
				log.Printf("retention: deleted %d stale open alerts", n)
			}
		}
		run()
		t := time.NewTicker(24 * time.Hour)
		defer t.Stop()
		for range t.C {
			run()
		}
	}()

	log.Printf("Server starting on port %s", cfg.Server.Port)
	log.Fatal(app.Listen(":" + cfg.Server.Port))
}

// buildApp wires middleware, routes and handlers. It is separate from main so a
// test can assert the public/admin auth boundary without a database. The admin
// handler is returned because main drives its offline-alert sweep.
func buildApp(cfg *config.Config, queries *database.Queries, deviceHub *hub.Hub) (*fiber.App, *admin.Handler) {
	// Ingest auth is off unless INGEST_REQUIRE_AUTH says otherwise: a device
	// then only names itself and no Ed25519 signature is checked.
	wsHandler := &ws.Handler{Queries: queries, Hub: deviceHub, RequireAuth: cfg.Ingest.RequireAuth}
	adminHandler := &admin.Handler{Queries: queries, Hub: deviceHub}
	publicHandler := public.NewHandler(queries, cfg.Public)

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

	// Public group: unauthenticated, GET only. Everything it returns is
	// aggregated across active stations, so there is nothing per-device to
	// protect. Rate limited per IP and gzip'd for the larger readings payload.
	publicGroup := app.Group("/api/v1/public",
		middleware.PublicLimiter(),
		compress.New(compress.Config{Level: compress.LevelBestSpeed}),
	)
	publicGroup.Get("/current", publicHandler.GetCurrent)
	publicGroup.Get("/readings", publicHandler.GetReadings)

	adminGroup := app.Group("/api/v1/admin", middleware.AdminAuth(cfg.Admin.MasterPassword, queries))
	adminGroup.Post("/devices", adminHandler.CreateDevice)
	adminGroup.Get("/devices", adminHandler.ListDevices)
	adminGroup.Get("/devices/:id", adminHandler.GetDevice)
	adminGroup.Delete("/devices/:id", adminHandler.DeleteDevice)
	adminGroup.Get("/devices/:id/weather/live", adminHandler.GetLiveWeather)
	adminGroup.Get("/devices/:id/weather/history", adminHandler.GetWeatherHistory)
	adminGroup.Get("/devices/:id/wifi/history", adminHandler.GetWifiHistory)
	adminGroup.Post("/devices/:id/commands", adminHandler.SendCommand)
	adminGroup.Get("/logs", adminHandler.ListLogs)
	adminGroup.Get("/alerts", adminHandler.ListAlerts)
	adminGroup.Post("/alerts/:id/ack", adminHandler.AckAlert)
	adminGroup.Get("/beacons", adminHandler.ListBeacons)
	adminGroup.Get("/pings", adminHandler.ListPings)

	return app, adminHandler
}

const docsHTML = `<!doctype html>
<html lang="en">
  <head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title>Weather Station API Docs</title>
    <style>body { margin: 0; }</style>
  </head>
  <body>
    <script id="api-reference" data-url="/swagger.json" data-configuration='{"layout": "modern", "theme": "halloween"}'></script>
    <script src="https://cdn.jsdelivr.net/npm/@scalar/api-reference"></script>
  </body>
</html>`
