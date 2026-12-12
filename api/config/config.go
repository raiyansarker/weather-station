package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Defaults for the unauthenticated public API.
const (
	DefaultStationTZ  = "Asia/Dhaka"
	DefaultLiveWindow = 90 * time.Minute
	DefaultPublicTTL  = 30 * time.Second
)

type Config struct {
	Admin    AdminConfig
	Server   ServerConfig
	Database DatabaseConfig
	Public   PublicConfig
	Ingest   IngestConfig
}

type AdminConfig struct {
	MasterPassword string
}

type ServerConfig struct {
	Port string
	CORS CORSConfig
}

type CORSConfig struct {
	AllowOrigins []string
}

type DatabaseConfig struct {
	URL string
}

// IngestConfig gates the device WebSocket (/ws/devices). With RequireAuth off —
// the default — a device only names itself in its `auth` frame and the Ed25519
// signature is neither requested nor checked, so any peer that knows a device ID
// can post readings as that device. Set INGEST_REQUIRE_AUTH=true to verify the
// signature against the device's stored SPKI key again.
type IngestConfig struct {
	RequireAuth bool
}

// PublicConfig tunes the unauthenticated /api/v1/public routes. StationTZ is
// the IANA zone that daily/monthly buckets are cut in and that is reported to
// clients; LiveWindow is how old a station's newest reading may be for /current
// to count it; CacheTTL is the in-process response cache lifetime.
type PublicConfig struct {
	StationTZ  string
	LiveWindow time.Duration
	CacheTTL   time.Duration
}

// Load reads optional .env (or ENV_FILE), then builds config from environment variables.
// Missing .env is fine when vars are already set in the process environment.
func Load() (*Config, error) {
	envFile := os.Getenv("ENV_FILE")
	if envFile == "" {
		envFile = ".env"
	}
	_ = godotenv.Load(envFile)

	liveWindow, err := durationEnv("PUBLIC_LIVE_WINDOW", DefaultLiveWindow)
	if err != nil {
		return nil, err
	}
	cacheTTL, err := durationEnv("PUBLIC_CACHE_TTL", DefaultPublicTTL)
	if err != nil {
		return nil, err
	}
	requireIngestAuth, err := boolEnv("INGEST_REQUIRE_AUTH", false)
	if err != nil {
		return nil, err
	}

	cfg := &Config{
		Admin: AdminConfig{
			MasterPassword: os.Getenv("ADMIN_MASTER_PASSWORD"),
		},
		Server: ServerConfig{
			Port: firstNonEmpty(os.Getenv("PORT"), "8000"),
			CORS: CORSConfig{
				AllowOrigins: splitCSV(os.Getenv("CORS_ALLOW_ORIGINS")),
			},
		},
		Database: DatabaseConfig{
			URL: firstNonEmpty(
				os.Getenv("DATABASE_URL"),
				"postgres://postgres:postgres@localhost:5432/weather_station?sslmode=disable",
			),
		},
		Public: PublicConfig{
			StationTZ:  firstNonEmpty(os.Getenv("STATION_TZ"), DefaultStationTZ),
			LiveWindow: liveWindow,
			CacheTTL:   cacheTTL,
		},
		Ingest: IngestConfig{
			RequireAuth: requireIngestAuth,
		},
	}

	if cfg.Admin.MasterPassword == "" {
		return nil, fmt.Errorf("ADMIN_MASTER_PASSWORD is required")
	}
	if len(cfg.Server.CORS.AllowOrigins) == 0 {
		cfg.Server.CORS.AllowOrigins = []string{"*"}
	}
	// Fail fast: a typo in STATION_TZ would otherwise turn every bucketed
	// public response into a 400.
	if _, err := time.LoadLocation(cfg.Public.StationTZ); err != nil {
		return nil, fmt.Errorf("STATION_TZ %q is not a valid IANA time zone: %w", cfg.Public.StationTZ, err)
	}

	return cfg, nil
}

// durationEnv parses a Go duration ("90m", "30s") and falls back to def when unset.
func durationEnv(name string, def time.Duration) (time.Duration, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return def, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("%s %q is not a valid duration: %w", name, raw, err)
	}
	if d <= 0 {
		return 0, fmt.Errorf("%s must be positive, got %q", name, raw)
	}
	return d, nil
}

// boolEnv parses a boolean environment variable and falls back to def when unset.
// Anything strconv.ParseBool does not accept is an error rather than a silent
// default, so a typo cannot quietly switch ingest auth back on or off.
func boolEnv(name string, def bool) (bool, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return def, nil
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("%s %q is not a boolean: %w", name, raw, err)
	}
	return v, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func splitCSV(v string) []string {
	if v == "" {
		return nil
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
