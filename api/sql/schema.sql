CREATE TABLE IF NOT EXISTS devices (
    id VARCHAR(26) PRIMARY KEY,
    device_id VARCHAR(50) NOT NULL UNIQUE,
    name TEXT NOT NULL,
    public_key_spki TEXT NOT NULL,
    location TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_seen_at TIMESTAMPTZ,
    -- Live snapshot fields (upserted in place; not historical series).
    wifi_rssi_dbm INTEGER,
    rtt_ms INTEGER,
    free_heap_kb INTEGER,
    uptime_sec INTEGER,
    firmware TEXT,
    ip TEXT,
    ssid TEXT,
    status_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS weather_readings (
    recorded_at TIMESTAMPTZ NOT NULL,
    id UUID NOT NULL DEFAULT gen_random_uuid(),
    device_id VARCHAR(26) NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    temperature_c DOUBLE PRECISION NOT NULL,
    relative_humidity_pct DOUBLE PRECISION NOT NULL,
    pressure_hpa DOUBLE PRECISION NOT NULL,
    light_level INTEGER NOT NULL,
    PRIMARY KEY (recorded_at, id)
);

-- Historical Wi‑Fi RSSI samples (appended on each status frame that includes rssi).
CREATE TABLE IF NOT EXISTS wifi_readings (
    recorded_at TIMESTAMPTZ NOT NULL,
    id UUID NOT NULL DEFAULT gen_random_uuid(),
    device_id VARCHAR(26) NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    rssi_dbm INTEGER NOT NULL,
    ssid TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (recorded_at, id)
);

CREATE INDEX IF NOT EXISTS wifi_readings_device_id_recorded_at_idx
    ON wifi_readings (device_id, recorded_at DESC);

CREATE TABLE IF NOT EXISTS device_logs (
    id UUID NOT NULL DEFAULT gen_random_uuid(),
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    device_id VARCHAR(26) NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    level TEXT NOT NULL,
    source TEXT NOT NULL DEFAULT 'device',
    message TEXT NOT NULL,
    fields JSONB NOT NULL DEFAULT '{}'::jsonb,
    PRIMARY KEY (recorded_at, id)
);

CREATE INDEX IF NOT EXISTS device_logs_device_id_recorded_at_idx
    ON device_logs (device_id, recorded_at DESC);

-- Historical beacon snapshots (appended on each device status frame).
CREATE TABLE IF NOT EXISTS device_beacons (
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    id UUID NOT NULL DEFAULT gen_random_uuid(),
    device_id VARCHAR(26) NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    wifi_rssi_dbm INTEGER,
    free_heap_kb INTEGER,
    uptime_sec INTEGER,
    firmware TEXT,
    ip TEXT,
    ssid TEXT,
    PRIMARY KEY (recorded_at, id)
);

CREATE INDEX IF NOT EXISTS device_beacons_recorded_at_idx
    ON device_beacons (recorded_at DESC);

CREATE INDEX IF NOT EXISTS device_beacons_device_id_recorded_at_idx
    ON device_beacons (device_id, recorded_at DESC);

-- Application-level RTT probe samples (appended on each device pong).
CREATE TABLE IF NOT EXISTS device_pings (
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    id UUID NOT NULL DEFAULT gen_random_uuid(),
    device_id VARCHAR(26) NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    latency_ms INTEGER NOT NULL,
    PRIMARY KEY (recorded_at, id)
);

CREATE INDEX IF NOT EXISTS device_pings_recorded_at_idx
    ON device_pings (recorded_at DESC);

-- Fleet events surfaced on the dashboard; acknowledged by an admin action.
CREATE TABLE IF NOT EXISTS fleet_alerts (
    id UUID NOT NULL DEFAULT gen_random_uuid(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    device_id VARCHAR(26) REFERENCES devices(id) ON DELETE CASCADE,
    severity TEXT NOT NULL,
    title TEXT NOT NULL,
    detail TEXT NOT NULL DEFAULT '',
    acknowledged BOOLEAN NOT NULL DEFAULT FALSE
);

CREATE INDEX IF NOT EXISTS fleet_alerts_created_at_idx
    ON fleet_alerts (created_at DESC);

CREATE INDEX IF NOT EXISTS fleet_alerts_open_idx
    ON fleet_alerts (acknowledged, created_at DESC);
