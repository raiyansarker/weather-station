package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	Admin    AdminConfig
	Server   ServerConfig
	Database DatabaseConfig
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

// Load reads optional .env (or ENV_FILE), then builds config from environment variables.
// Missing .env is fine when vars are already set in the process environment.
func Load() (*Config, error) {
	envFile := os.Getenv("ENV_FILE")
	if envFile == "" {
		envFile = ".env"
	}
	_ = godotenv.Load(envFile)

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
	}

	if cfg.Admin.MasterPassword == "" {
		return nil, fmt.Errorf("ADMIN_MASTER_PASSWORD is required")
	}
	if len(cfg.Server.CORS.AllowOrigins) == 0 {
		cfg.Server.CORS.AllowOrigins = []string{"*"}
	}

	return cfg, nil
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
