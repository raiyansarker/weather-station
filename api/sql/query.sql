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
-- DISTINCT ON picks each active station's own newest reading; the outer filter
-- then drops stations that have not reported inside the live window.
SELECT latest.device_id,
       latest.recorded_at,
       latest.temperature_c,
       latest.relative_humidity_pct,
       latest.pressure_hpa
FROM (
    SELECT DISTINCT ON (r.device_id)
        r.device_id,
        r.recorded_at,
        r.temperature_c,
        r.relative_humidity_pct,
        r.pressure_hpa
    FROM weather_readings r
    JOIN devices d ON d.id = r.device_id
    WHERE d.status = 'active'
    ORDER BY r.device_id, r.recorded_at DESC
) AS latest
WHERE latest.recorded_at >= sqlc.arg('since')::timestamptz
ORDER BY latest.recorded_at DESC;

-- name: GetHourlyStationSummaries :many
-- Stage one of the two-stage mean: one row per (local-hour bucket, station).
-- date_trunc runs on the STATION_TZ wall clock so bucket edges are local hours;
-- the result is converted back to timestamptz. The handler averages the
-- per-station means (stage two) so a chatty station cannot outvote a quiet one.
SELECT (date_trunc('hour', r.recorded_at AT TIME ZONE sqlc.arg('tz')::text) AT TIME ZONE sqlc.arg('tz')::text)::timestamptz AS bucket_start,
       r.device_id,
       avg(r.temperature_c)::double precision AS temperature_mean,
       min(r.temperature_c)::double precision AS temperature_min,
       max(r.temperature_c)::double precision AS temperature_max,
       avg(r.relative_humidity_pct)::double precision AS humidity_mean,
       min(r.relative_humidity_pct)::double precision AS humidity_min,
       max(r.relative_humidity_pct)::double precision AS humidity_max,
       avg(r.pressure_hpa)::double precision AS pressure_mean,
       min(r.pressure_hpa)::double precision AS pressure_min,
       max(r.pressure_hpa)::double precision AS pressure_max,
       count(*)::bigint AS samples
FROM weather_readings r
JOIN devices d ON d.id = r.device_id
WHERE d.status = 'active'
  AND r.recorded_at >= sqlc.arg('from_time')::timestamptz
  AND r.recorded_at < sqlc.arg('to_time')::timestamptz
GROUP BY 1, 2
ORDER BY 1 ASC, 2 ASC;

-- name: GetDailyStationSummaries :many
-- Same shape as GetHourlyStationSummaries with local-day buckets.
SELECT (date_trunc('day', r.recorded_at AT TIME ZONE sqlc.arg('tz')::text) AT TIME ZONE sqlc.arg('tz')::text)::timestamptz AS bucket_start,
       r.device_id,
       avg(r.temperature_c)::double precision AS temperature_mean,
       min(r.temperature_c)::double precision AS temperature_min,
       max(r.temperature_c)::double precision AS temperature_max,
       avg(r.relative_humidity_pct)::double precision AS humidity_mean,
       min(r.relative_humidity_pct)::double precision AS humidity_min,
       max(r.relative_humidity_pct)::double precision AS humidity_max,
       avg(r.pressure_hpa)::double precision AS pressure_mean,
       min(r.pressure_hpa)::double precision AS pressure_min,
       max(r.pressure_hpa)::double precision AS pressure_max,
       count(*)::bigint AS samples
FROM weather_readings r
JOIN devices d ON d.id = r.device_id
WHERE d.status = 'active'
  AND r.recorded_at >= sqlc.arg('from_time')::timestamptz
  AND r.recorded_at < sqlc.arg('to_time')::timestamptz
GROUP BY 1, 2
ORDER BY 1 ASC, 2 ASC;
