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
-- One row per active station that has at least one usable metric inside the live
-- window, carrying each metric's own newest *plausible* reading and timestamp.
-- The three metrics are independent: a station whose barometer is dead still
-- reports temperature and humidity (and pressure comes back NULL), instead of
-- being dropped as a whole. A station with nothing usable produces no row, so it
-- is not counted as reporting.
--
-- Shape: one LATERAL probe per metric, each an index range scan on
-- weather_readings backwards from now for a single device (cheap with the
-- primary key on (recorded_at, id), and the metric predicate rides along in the
-- filter). Probing per metric is what lets the three timestamps differ.
-- Bounds and rationale: see the is_valid_* predicates in
-- GetHourlyStationSummaries.
--
-- NULL handling: a metric the lateral found nothing for comes back with a NULL
-- timestamp, and sqlc v1.31.1 types these value columns as NOT NULL (it does not
-- infer NULLness through a LEFT JOIN), which would make scanning a SQL NULL into
-- float64 fail at runtime. The value is therefore COALESCEd to a placeholder and
-- each metric's timestamp is the validity signal: the Go layer reads a value
-- only when its timestamp is set.
SELECT d.id AS device_id,
       COALESCE(t.temperature_c, 0) AS temperature_c,
       t.recorded_at AS temperature_recorded_at,
       COALESCE(h.relative_humidity_pct, 0) AS relative_humidity_pct,
       h.recorded_at AS humidity_recorded_at,
       COALESCE(p.pressure_hpa, 0) AS pressure_hpa,
       p.recorded_at AS pressure_recorded_at
FROM devices d
LEFT JOIN LATERAL (
    SELECT r.temperature_c, r.recorded_at
    FROM weather_readings r
    WHERE r.device_id = d.id
      AND r.recorded_at >= sqlc.arg('since')::timestamptz
      AND r.temperature_c BETWEEN -40 AND 60
    ORDER BY r.recorded_at DESC
    LIMIT 1
) AS t ON TRUE
LEFT JOIN LATERAL (
    SELECT r.relative_humidity_pct, r.recorded_at
    FROM weather_readings r
    WHERE r.device_id = d.id
      AND r.recorded_at >= sqlc.arg('since')::timestamptz
      AND r.relative_humidity_pct > 0 AND r.relative_humidity_pct <= 100
    ORDER BY r.recorded_at DESC
    LIMIT 1
) AS h ON TRUE
LEFT JOIN LATERAL (
    SELECT r.pressure_hpa, r.recorded_at
    FROM weather_readings r
    WHERE r.device_id = d.id
      AND r.recorded_at >= sqlc.arg('since')::timestamptz
      AND r.pressure_hpa BETWEEN 800 AND 1100
    ORDER BY r.recorded_at DESC
    LIMIT 1
) AS p ON TRUE
WHERE d.status = 'active'
  AND (t.recorded_at IS NOT NULL
       OR h.recorded_at IS NOT NULL
       OR p.recorded_at IS NOT NULL)
ORDER BY GREATEST(t.recorded_at, h.recorded_at, p.recorded_at) DESC;

-- name: GetHourlyStationSummaries :many
-- Stage one of the two-stage mean: one row per (local-hour bucket, station),
-- with every metric summarised *independently*. date_trunc runs on the
-- STATION_TZ wall clock so bucket edges are local hours; the result is converted
-- back to timestamptz. The handler averages the per-station means (stage two) so
-- a chatty station cannot outvote a quiet one.
--
-- Plausibility is judged per metric, so a dead barometer does not take
-- temperature and humidity down with it: each metric's avg/min/max carries its
-- own FILTER, its *_samples counts only the values that were summed, its
-- *_rejected counts only that metric's dropped values. HAVING keeps a station
-- row while ANY metric is valid.
--
-- NULL handling: a metric with nothing valid in the bucket aggregates to SQL
-- NULL, but sqlc v1.31.1 types these aggregates as NOT NULL and scanning a NULL
-- into float64 fails at runtime. The value is therefore COALESCEd to a
-- placeholder and *_samples is the validity signal: the Go layer drops a metric
-- whose sample count is 0, so the placeholder is never averaged, published or
-- mistaken for a measurement.
WITH readings AS (
    SELECT date_trunc('hour', r.recorded_at AT TIME ZONE sqlc.arg('tz')::text) AS bucket_local,
           r.device_id,
           r.temperature_c,
           r.relative_humidity_pct,
           r.pressure_hpa,
           -- Per-metric plausibility bounds for the public API only. A failed
           -- AHT20 read lands as -50 °C / 0 %, a failing BMP280 reports
           -- ~620 hPa. Those are real rows (the admin endpoints keep serving
           -- them verbatim); public aggregates must not see them, and one bad
           -- metric must not invalidate the other two.
           (r.temperature_c BETWEEN -40 AND 60) AS is_valid_temperature,
           (r.relative_humidity_pct > 0 AND r.relative_humidity_pct <= 100) AS is_valid_humidity,
           (r.pressure_hpa BETWEEN 800 AND 1100) AS is_valid_pressure
    FROM weather_readings r
    JOIN devices d ON d.id = r.device_id
    WHERE d.status = 'active'
      AND r.recorded_at >= sqlc.arg('from_time')::timestamptz
      AND r.recorded_at < sqlc.arg('to_time')::timestamptz
)
SELECT (bucket_local AT TIME ZONE sqlc.arg('tz')::text)::timestamptz AS bucket_start,
       device_id,
       COALESCE(avg(temperature_c) FILTER (WHERE is_valid_temperature), 0)::double precision AS temperature_mean,
       COALESCE(min(temperature_c) FILTER (WHERE is_valid_temperature), 0)::double precision AS temperature_min,
       COALESCE(max(temperature_c) FILTER (WHERE is_valid_temperature), 0)::double precision AS temperature_max,
       count(*) FILTER (WHERE is_valid_temperature) AS temperature_samples,
       count(*) FILTER (WHERE NOT is_valid_temperature) AS temperature_rejected,
       COALESCE(avg(relative_humidity_pct) FILTER (WHERE is_valid_humidity), 0)::double precision AS humidity_mean,
       COALESCE(min(relative_humidity_pct) FILTER (WHERE is_valid_humidity), 0)::double precision AS humidity_min,
       COALESCE(max(relative_humidity_pct) FILTER (WHERE is_valid_humidity), 0)::double precision AS humidity_max,
       count(*) FILTER (WHERE is_valid_humidity) AS humidity_samples,
       count(*) FILTER (WHERE NOT is_valid_humidity) AS humidity_rejected,
       COALESCE(avg(pressure_hpa) FILTER (WHERE is_valid_pressure), 0)::double precision AS pressure_mean,
       COALESCE(min(pressure_hpa) FILTER (WHERE is_valid_pressure), 0)::double precision AS pressure_min,
       COALESCE(max(pressure_hpa) FILTER (WHERE is_valid_pressure), 0)::double precision AS pressure_max,
       count(*) FILTER (WHERE is_valid_pressure) AS pressure_samples,
       count(*) FILTER (WHERE NOT is_valid_pressure) AS pressure_rejected
FROM readings
GROUP BY bucket_local, device_id
HAVING count(*) FILTER (WHERE is_valid_temperature) > 0
    OR count(*) FILTER (WHERE is_valid_humidity) > 0
    OR count(*) FILTER (WHERE is_valid_pressure) > 0
ORDER BY 1 ASC, 2 ASC;

-- name: GetDailyStationSummaries :many
-- Same per-metric shape as GetHourlyStationSummaries with local-day buckets: one
-- row per (bucket, station), per-metric FILTER on every aggregate, per-metric
-- sample counts that say whether that metric exists here (see the NULL handling
-- note above), and HAVING kept while any metric is valid.
WITH readings AS (
    SELECT date_trunc('day', r.recorded_at AT TIME ZONE sqlc.arg('tz')::text) AS bucket_local,
           r.device_id,
           r.temperature_c,
           r.relative_humidity_pct,
           r.pressure_hpa,
           -- Per-metric plausibility bounds for the public API only (see
           -- GetHourlyStationSummaries for the rationale and the symptoms).
           (r.temperature_c BETWEEN -40 AND 60) AS is_valid_temperature,
           (r.relative_humidity_pct > 0 AND r.relative_humidity_pct <= 100) AS is_valid_humidity,
           (r.pressure_hpa BETWEEN 800 AND 1100) AS is_valid_pressure
    FROM weather_readings r
    JOIN devices d ON d.id = r.device_id
    WHERE d.status = 'active'
      AND r.recorded_at >= sqlc.arg('from_time')::timestamptz
      AND r.recorded_at < sqlc.arg('to_time')::timestamptz
)
SELECT (bucket_local AT TIME ZONE sqlc.arg('tz')::text)::timestamptz AS bucket_start,
       device_id,
       COALESCE(avg(temperature_c) FILTER (WHERE is_valid_temperature), 0)::double precision AS temperature_mean,
       COALESCE(min(temperature_c) FILTER (WHERE is_valid_temperature), 0)::double precision AS temperature_min,
       COALESCE(max(temperature_c) FILTER (WHERE is_valid_temperature), 0)::double precision AS temperature_max,
       count(*) FILTER (WHERE is_valid_temperature) AS temperature_samples,
       count(*) FILTER (WHERE NOT is_valid_temperature) AS temperature_rejected,
       COALESCE(avg(relative_humidity_pct) FILTER (WHERE is_valid_humidity), 0)::double precision AS humidity_mean,
       COALESCE(min(relative_humidity_pct) FILTER (WHERE is_valid_humidity), 0)::double precision AS humidity_min,
       COALESCE(max(relative_humidity_pct) FILTER (WHERE is_valid_humidity), 0)::double precision AS humidity_max,
       count(*) FILTER (WHERE is_valid_humidity) AS humidity_samples,
       count(*) FILTER (WHERE NOT is_valid_humidity) AS humidity_rejected,
       COALESCE(avg(pressure_hpa) FILTER (WHERE is_valid_pressure), 0)::double precision AS pressure_mean,
       COALESCE(min(pressure_hpa) FILTER (WHERE is_valid_pressure), 0)::double precision AS pressure_min,
       COALESCE(max(pressure_hpa) FILTER (WHERE is_valid_pressure), 0)::double precision AS pressure_max,
       count(*) FILTER (WHERE is_valid_pressure) AS pressure_samples,
       count(*) FILTER (WHERE NOT is_valid_pressure) AS pressure_rejected
FROM readings
GROUP BY bucket_local, device_id
HAVING count(*) FILTER (WHERE is_valid_temperature) > 0
    OR count(*) FILTER (WHERE is_valid_humidity) > 0
    OR count(*) FILTER (WHERE is_valid_pressure) > 0
ORDER BY 1 ASC, 2 ASC;
