package database

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var DBQueries *Queries
var Pool *pgxpool.Pool

// ConnectDB opens the pool, applies schema from sql/schema.sql, and optionally
// creates a Timescale hypertable when the extension is available.
func ConnectDB(dsn string) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		log.Fatalf("Failed to parse database URL: %v", err)
	}
	// Avoid prepared-statement plan cache issues after DDL / schema churn
	// (SQLSTATE 0A000: cached plan must not change result type).
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol

	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	log.Println("Database connection successfully opened")

	schemaPath := findSchemaPath()
	schemaSQL, err := os.ReadFile(schemaPath)
	if err != nil {
		log.Fatalf("Failed to read schema %s: %v", schemaPath, err)
	}

	ctx := context.Background()

	// Older schemas used the human device_id as the primary key. Drop and
	// recreate so ULID primary keys can be applied cleanly.
	_, _ = pool.Exec(ctx, `
DO $$
BEGIN
	IF EXISTS (
		SELECT 1 FROM information_schema.columns
		WHERE table_name = 'device_logs' AND column_name = 'device_id' AND is_nullable = 'NO'
	) THEN
		ALTER TABLE device_logs ALTER COLUMN device_id DROP NOT NULL;
	END IF;

	IF EXISTS (
		SELECT 1 FROM information_schema.tables WHERE table_name = 'devices'
	) AND NOT EXISTS (
		SELECT 1 FROM information_schema.columns
		WHERE table_name = 'devices' AND column_name = 'device_id'
	) THEN
		DROP TABLE IF EXISTS weather_readings CASCADE;
		DROP TABLE IF EXISTS devices CASCADE;
	END IF;
END $$;
`)

	if _, err := pool.Exec(ctx, string(schemaSQL)); err != nil {
		log.Fatalf("Failed to migrate database schemas: %v", err)
	}

	// Best-effort upgrades from earlier schema versions.
	_, _ = pool.Exec(ctx, `
DO $$
BEGIN
	IF EXISTS (
		SELECT 1 FROM information_schema.columns
		WHERE table_name = 'devices' AND column_name = 'credential_hash'
	) AND NOT EXISTS (
		SELECT 1 FROM information_schema.columns
		WHERE table_name = 'devices' AND column_name = 'public_key_spki'
	) THEN
		ALTER TABLE devices RENAME COLUMN credential_hash TO public_key_spki;
	END IF;

	IF EXISTS (
		SELECT 1 FROM information_schema.tables WHERE table_name = 'devices'
	) AND NOT EXISTS (
		SELECT 1 FROM information_schema.columns
		WHERE table_name = 'devices' AND column_name = 'location'
	) THEN
		ALTER TABLE devices ADD COLUMN location TEXT NOT NULL DEFAULT '';
	END IF;

	IF EXISTS (
		SELECT 1 FROM information_schema.tables WHERE table_name = 'devices'
	) AND NOT EXISTS (
		SELECT 1 FROM information_schema.columns
		WHERE table_name = 'devices' AND column_name = 'wifi_rssi_dbm'
	) THEN
		ALTER TABLE devices ADD COLUMN wifi_rssi_dbm INTEGER;
		ALTER TABLE devices ADD COLUMN rtt_ms INTEGER;
		ALTER TABLE devices ADD COLUMN free_heap_kb INTEGER;
		ALTER TABLE devices ADD COLUMN uptime_sec INTEGER;
		ALTER TABLE devices ADD COLUMN firmware TEXT;
		ALTER TABLE devices ADD COLUMN ip TEXT;
		ALTER TABLE devices ADD COLUMN ssid TEXT;
		ALTER TABLE devices ADD COLUMN status_at TIMESTAMPTZ;
	END IF;

	IF EXISTS (
		SELECT 1 FROM information_schema.tables WHERE table_name = 'devices'
	) AND NOT EXISTS (
		SELECT 1 FROM information_schema.columns
		WHERE table_name = 'devices' AND column_name = 'ssid'
	) THEN
		ALTER TABLE devices ADD COLUMN ssid TEXT;
	END IF;
END $$;
`)

	// Best-effort Timescale hypertable; ignore if extension is absent.
	_, tsErr := pool.Exec(ctx, `
DO $$
BEGIN
	IF EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'timescaledb') THEN
		IF NOT EXISTS (
			SELECT 1 FROM timescaledb_information.hypertables
			WHERE hypertable_name = 'weather_readings'
		) THEN
			PERFORM create_hypertable('weather_readings', 'recorded_at', if_not_exists => TRUE);
		END IF;
	END IF;
END $$;
`)
	if tsErr != nil {
		log.Printf("Timescale hypertable setup skipped: %v", tsErr)
	}

	log.Println("Database schemas migrated successfully")

	// Drop cached prepared statements from this pool. Schema changes (e.g. column
	// types) otherwise surface as SQLSTATE 0A000 "cached plan must not change
	// result type" on later queries like GetLiveWeatherByDevice.
	pool.Reset()

	Pool = pool
	DBQueries = New(pool)
}

func findSchemaPath() string {
	candidates := []string{
		"sql/schema.sql",
		filepath.Join("api", "sql", "schema.sql"),
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return "sql/schema.sql"
}

// Close closes the connection pool if open.
func Close() {
	if Pool != nil {
		Pool.Close()
	}
}

func EnsureConnected() error {
	if DBQueries == nil || Pool == nil {
		return fmt.Errorf("database not connected")
	}
	return nil
}
