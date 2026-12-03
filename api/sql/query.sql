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
    $1, $2, $3, $4, $5, $6
) RETURNING *;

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
