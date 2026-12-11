-- name: GetDeviceByID :one
SELECT * FROM devices WHERE id = $1 LIMIT 1;

-- name: GetDeviceByDeviceID :one
SELECT * FROM devices WHERE device_id = $1 LIMIT 1;

-- name: ListDevices :many
SELECT * FROM devices ORDER BY created_at ASC;

-- name: CreateDevice :one
INSERT INTO devices (id, device_id, name, public_key_spki, location)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: DeleteDevice :exec
DELETE FROM devices WHERE id = $1;

-- name: DeleteWeatherReadingsByDevice :exec
DELETE FROM weather_readings WHERE device_id = $1;

-- name: UpdateDeviceLastSeen :exec
UPDATE devices SET last_seen_at = NOW() WHERE id = $1;

-- name: UpdateDeviceStatus :exec
UPDATE devices SET
    wifi_rssi_dbm = COALESCE(sqlc.narg('wifi_rssi_dbm'), wifi_rssi_dbm),
    free_heap_kb = COALESCE(sqlc.narg('free_heap_kb'), free_heap_kb),
    uptime_sec = COALESCE(sqlc.narg('uptime_sec'), uptime_sec),
    firmware = COALESCE(sqlc.narg('firmware'), firmware),
    ip = COALESCE(sqlc.narg('ip'), ip),
    ssid = COALESCE(sqlc.narg('ssid'), ssid),
    status_at = NOW(),
    last_seen_at = NOW()
WHERE id = sqlc.arg('id');

-- name: UpdateDeviceRTT :exec
UPDATE devices SET
    rtt_ms = $2,
    status_at = NOW(),
    last_seen_at = NOW()
WHERE id = $1;

-- name: InsertWeatherReading :one
INSERT INTO weather_readings (
    recorded_at, device_id, temperature_c, relative_humidity_pct, pressure_hpa, light_level
) VALUES (
    $1, $2, $3, $4, $5, $6
) RETURNING *;

-- name: GetLiveWeatherByDevice :one
SELECT * FROM weather_readings
WHERE device_id = $1
ORDER BY recorded_at DESC
LIMIT 1;

-- name: GetWeatherHistoryByDevice :many
SELECT * FROM weather_readings
WHERE device_id = $1
  AND recorded_at >= $2
  AND recorded_at < $3
ORDER BY recorded_at ASC;

-- name: InsertWifiReading :one
INSERT INTO wifi_readings (recorded_at, device_id, rssi_dbm, ssid)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetWifiHistoryByDevice :many
SELECT * FROM wifi_readings
WHERE device_id = $1
  AND recorded_at >= $2
  AND recorded_at < $3
ORDER BY recorded_at ASC;

-- name: DeleteWifiReadingsByDevice :exec
DELETE FROM wifi_readings WHERE device_id = $1;

-- name: InsertDeviceLog :one
INSERT INTO device_logs (
    recorded_at, device_id, level, source, message, fields
) VALUES (
    sqlc.arg('recorded_at'),
    sqlc.narg('device_id')::text,
    sqlc.arg('level'),
    sqlc.arg('source'),
    sqlc.arg('message'),
    sqlc.arg('fields')::text::jsonb
) RETURNING *;

-- name: DeleteOldDeviceLogs :execrows
DELETE FROM device_logs WHERE recorded_at < $1;

-- name: DeleteOldBeacons :execrows
DELETE FROM device_beacons WHERE recorded_at < $1;

-- name: DeleteOldPings :execrows
DELETE FROM device_pings WHERE recorded_at < $1;

-- name: DeleteOldAcknowledgedAlerts :execrows
DELETE FROM fleet_alerts WHERE acknowledged = TRUE AND created_at < $1;

-- name: DeleteOldOpenAlerts :execrows
DELETE FROM fleet_alerts WHERE acknowledged = FALSE AND created_at < $1;

-- name: CountDeviceLogs :one
SELECT count(*)::bigint
FROM device_logs
WHERE (sqlc.narg('device_id')::text IS NULL OR device_id = sqlc.narg('device_id'))
  AND (sqlc.narg('level')::text IS NULL OR level = sqlc.narg('level'))
  AND (sqlc.narg('source')::text IS NULL OR source = sqlc.narg('source'))
  AND (sqlc.narg('q')::text IS NULL OR message ILIKE '%' || sqlc.narg('q') || '%');

-- name: ListDeviceLogs :many
SELECT *
FROM device_logs
WHERE (sqlc.narg('device_id')::text IS NULL OR device_id = sqlc.narg('device_id'))
  AND (sqlc.narg('level')::text IS NULL OR level = sqlc.narg('level'))
  AND (sqlc.narg('source')::text IS NULL OR source = sqlc.narg('source'))
  AND (sqlc.narg('q')::text IS NULL OR message ILIKE '%' || sqlc.narg('q') || '%')
ORDER BY recorded_at DESC
LIMIT sqlc.arg('limit_count') OFFSET sqlc.arg('offset_count');

-- name: InsertDeviceBeacon :one
INSERT INTO device_beacons (
    device_id, wifi_rssi_dbm, free_heap_kb, uptime_sec, firmware, ip, ssid
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
) RETURNING *;

-- name: ListRecentBeacons :many
SELECT * FROM device_beacons
WHERE (sqlc.narg('device_id')::text IS NULL OR device_id = sqlc.narg('device_id'))
  AND (sqlc.narg('from_time')::timestamptz IS NULL OR recorded_at >= sqlc.narg('from_time'))
ORDER BY recorded_at DESC
LIMIT sqlc.arg('limit_count');

-- name: InsertDevicePing :one
INSERT INTO device_pings (device_id, latency_ms)
VALUES ($1, $2)
RETURNING *;

-- name: ListRecentPings :many
SELECT * FROM device_pings
WHERE (sqlc.narg('device_id')::text IS NULL OR device_id = sqlc.narg('device_id'))
  AND (sqlc.narg('from_time')::timestamptz IS NULL OR recorded_at >= sqlc.narg('from_time'))
ORDER BY recorded_at ASC
LIMIT sqlc.arg('limit_count');

-- name: InsertFleetAlert :one
INSERT INTO fleet_alerts (device_id, severity, title, detail)
VALUES (sqlc.narg('device_id')::text, sqlc.arg('severity'), sqlc.arg('title'), sqlc.arg('detail'))
RETURNING *;

-- name: ListFleetAlerts :many
SELECT * FROM fleet_alerts
WHERE (sqlc.narg('acknowledged')::boolean IS NULL OR acknowledged = sqlc.narg('acknowledged'))
  AND (sqlc.narg('severity')::text IS NULL OR severity = sqlc.narg('severity'))
ORDER BY created_at DESC
LIMIT sqlc.arg('limit_count') OFFSET sqlc.arg('offset_count');

-- name: CountFleetAlerts :one
SELECT count(*)::bigint FROM fleet_alerts
WHERE (sqlc.narg('acknowledged')::boolean IS NULL OR acknowledged = sqlc.narg('acknowledged'))
  AND (sqlc.narg('severity')::text IS NULL OR severity = sqlc.narg('severity'));

-- name: CountOpenFleetAlerts :one
SELECT count(*)::bigint FROM fleet_alerts WHERE acknowledged = FALSE;

-- name: AcknowledgeFleetAlert :exec
UPDATE fleet_alerts SET acknowledged = TRUE WHERE id = $1;

-- name: ResolveOpenFleetAlerts :execrows
UPDATE fleet_alerts SET acknowledged = TRUE
WHERE acknowledged = FALSE
  AND title = sqlc.arg('title')
  AND (sqlc.narg('device_id')::text IS NULL OR device_id = sqlc.narg('device_id'));

-- name: HasOpenAlert :one
SELECT EXISTS (
    SELECT 1 FROM fleet_alerts
    WHERE device_id = sqlc.narg('device_id')::text
      AND acknowledged = FALSE
      AND title = sqlc.arg('title')
);

-- name: CountActiveDevices :one
-- Public API: registry size for the network summary. No device identifiers.
SELECT count(*)::bigint FROM devices WHERE status = 'active';

-- name: GetObservingSince :one
SELECT min(recorded_at)::timestamptz AS observing_since FROM weather_readings;

-- name: GetNewestReadingInWindow :one
SELECT max(r.recorded_at)::timestamptz AS newest_reading_at
FROM weather_readings r
JOIN devices d ON d.id = r.device_id
WHERE d.status = 'active'
  AND r.recorded_at >= sqlc.arg('from_time')::timestamptz
  AND r.recorded_at < sqlc.arg('to_time')::timestamptz;

-- name: GetLatestReadingsPerActiveDevice :many
-- DISTINCT ON picks each active station's own newest *plausible* reading, so a
-- read-failure frame can never be the value /current headlines: an invalid
-- newest frame is skipped and the station's previous valid reading is used.
-- The outer filter then drops stations that have not reported inside the live
-- window. Bounds and rationale: see the is_valid predicate below.
WITH active_readings AS (
    SELECT r.device_id,
           r.recorded_at,
           r.temperature_c,
           r.relative_humidity_pct,
           r.pressure_hpa,
           -- Plausibility bounds for the public API only. AHT20 read failures
           -- land as -50 °C / 0 %, and a failing BMP280 reports ~620 hPa; such
           -- rows would otherwise headline /current and poison every bucket.
           -- Admin endpoints keep returning the raw rows: nothing else filters.
           (r.temperature_c BETWEEN -40 AND 60
               AND r.relative_humidity_pct > 0 AND r.relative_humidity_pct <= 100
               AND r.pressure_hpa BETWEEN 800 AND 1100) AS is_valid
    FROM weather_readings r
    JOIN devices d ON d.id = r.device_id
    WHERE d.status = 'active'
)
SELECT latest.device_id,
       latest.recorded_at,
       latest.temperature_c,
       latest.relative_humidity_pct,
       latest.pressure_hpa
FROM (
    SELECT DISTINCT ON (a.device_id)
        a.device_id,
        a.recorded_at,
        a.temperature_c,
        a.relative_humidity_pct,
        a.pressure_hpa
    FROM active_readings a
    WHERE a.is_valid
      AND a.recorded_at >= sqlc.arg('since')::timestamptz
    ORDER BY a.device_id, a.recorded_at DESC
) AS latest
ORDER BY latest.recorded_at DESC;

-- name: GetHourlyStationSummaries :many
-- Stage one of the two-stage mean: one row per (local-hour bucket, station).
-- date_trunc runs on the STATION_TZ wall clock so bucket edges are local hours;
-- the result is converted back to timestamptz. The handler averages the
-- per-station means (stage two) so a chatty station cannot outvote a quiet one.
--
-- Implausible readings never enter an aggregate: every avg/min/max carries
-- FILTER (WHERE is_valid), samples counts only the readings that were summed,
-- rejected counts the ones dropped, and HAVING removes a station that has
-- nothing valid left in the bucket so it cannot inflate the station count or
-- emit NULL stats. Bounds and rationale: see the is_valid predicate below.
WITH readings AS (
    SELECT date_trunc('hour', r.recorded_at AT TIME ZONE sqlc.arg('tz')::text) AS bucket_local,
           r.device_id,
           r.temperature_c,
           r.relative_humidity_pct,
           r.pressure_hpa,
           -- Plausibility bounds for the public API only. AHT20 read failures
           -- land as -50 °C / 0 %, and a failing BMP280 reports ~620 hPa; such
           -- rows would otherwise poison every mean/min/max here. Admin
           -- endpoints keep returning the raw rows: nothing else filters.
           (r.temperature_c BETWEEN -40 AND 60
               AND r.relative_humidity_pct > 0 AND r.relative_humidity_pct <= 100
               AND r.pressure_hpa BETWEEN 800 AND 1100) AS is_valid
    FROM weather_readings r
    JOIN devices d ON d.id = r.device_id
    WHERE d.status = 'active'
      AND r.recorded_at >= sqlc.arg('from_time')::timestamptz
      AND r.recorded_at < sqlc.arg('to_time')::timestamptz
)
SELECT (bucket_local AT TIME ZONE sqlc.arg('tz')::text)::timestamptz AS bucket_start,
       device_id,
       (avg(temperature_c) FILTER (WHERE is_valid))::double precision AS temperature_mean,
       (min(temperature_c) FILTER (WHERE is_valid))::double precision AS temperature_min,
       (max(temperature_c) FILTER (WHERE is_valid))::double precision AS temperature_max,
       (avg(relative_humidity_pct) FILTER (WHERE is_valid))::double precision AS humidity_mean,
       (min(relative_humidity_pct) FILTER (WHERE is_valid))::double precision AS humidity_min,
       (max(relative_humidity_pct) FILTER (WHERE is_valid))::double precision AS humidity_max,
       (avg(pressure_hpa) FILTER (WHERE is_valid))::double precision AS pressure_mean,
       (min(pressure_hpa) FILTER (WHERE is_valid))::double precision AS pressure_min,
       (max(pressure_hpa) FILTER (WHERE is_valid))::double precision AS pressure_max,
       count(*) FILTER (WHERE is_valid) AS samples,
       count(*) FILTER (WHERE NOT is_valid) AS rejected
FROM readings
GROUP BY bucket_local, device_id
HAVING count(*) FILTER (WHERE is_valid) > 0
ORDER BY 1 ASC, 2 ASC;

-- name: GetDailyStationSummaries :many
-- Same shape as GetHourlyStationSummaries with local-day buckets: implied rows
-- only, FILTER (WHERE is_valid) on every aggregate, HAVING drops stations with
-- nothing valid, and rejected counts the dropped readings.
WITH readings AS (
    SELECT date_trunc('day', r.recorded_at AT TIME ZONE sqlc.arg('tz')::text) AS bucket_local,
           r.device_id,
           r.temperature_c,
           r.relative_humidity_pct,
           r.pressure_hpa,
           -- Plausibility bounds for the public API only. AHT20 read failures
           -- land as -50 °C / 0 %, and a failing BMP280 reports ~620 hPa; such
           -- rows would otherwise poison every mean/min/max here. Admin
           -- endpoints keep returning the raw rows: nothing else filters.
           (r.temperature_c BETWEEN -40 AND 60
               AND r.relative_humidity_pct > 0 AND r.relative_humidity_pct <= 100
               AND r.pressure_hpa BETWEEN 800 AND 1100) AS is_valid
    FROM weather_readings r
    JOIN devices d ON d.id = r.device_id
    WHERE d.status = 'active'
      AND r.recorded_at >= sqlc.arg('from_time')::timestamptz
      AND r.recorded_at < sqlc.arg('to_time')::timestamptz
)
SELECT (bucket_local AT TIME ZONE sqlc.arg('tz')::text)::timestamptz AS bucket_start,
       device_id,
       (avg(temperature_c) FILTER (WHERE is_valid))::double precision AS temperature_mean,
       (min(temperature_c) FILTER (WHERE is_valid))::double precision AS temperature_min,
       (max(temperature_c) FILTER (WHERE is_valid))::double precision AS temperature_max,
       (avg(relative_humidity_pct) FILTER (WHERE is_valid))::double precision AS humidity_mean,
       (min(relative_humidity_pct) FILTER (WHERE is_valid))::double precision AS humidity_min,
       (max(relative_humidity_pct) FILTER (WHERE is_valid))::double precision AS humidity_max,
       (avg(pressure_hpa) FILTER (WHERE is_valid))::double precision AS pressure_mean,
       (min(pressure_hpa) FILTER (WHERE is_valid))::double precision AS pressure_min,
       (max(pressure_hpa) FILTER (WHERE is_valid))::double precision AS pressure_max,
       count(*) FILTER (WHERE is_valid) AS samples,
       count(*) FILTER (WHERE NOT is_valid) AS rejected
FROM readings
GROUP BY bucket_local, device_id
HAVING count(*) FILTER (WHERE is_valid) > 0
ORDER BY 1 ASC, 2 ASC;
