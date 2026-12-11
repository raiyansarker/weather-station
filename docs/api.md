# Admin HTTP API

Served by the Fiber app in `api/main.go`. Handlers live in `api/handlers/admin/`, response models in `api/models/models.go`.

- Base path: `/api/v1/admin`, except `/health`, `/docs`, `/swagger.json` and the unauthenticated, aggregated `/api/v1/public` routes described under [Public API](#public-api).
- Content type: `application/json` for request and response bodies.
- Timestamps: RFC3339 on input, RFC3339 with sub-second precision on output.
- `:id` path parameters are the **ULID primary key** (`devices.id`), not the string `device_id`.

## Authentication

Every `/api/v1/admin` route passes through `middleware.AdminAuth`. The credential is `ADMIN_MASTER_PASSWORD`, accepted as either header:

| Header | Value |
| --- | --- |
| `X-Api-Key` | the master password |
| `Authorization` | `Bearer <master password>` |

`X-Api-Key` wins when both are present. The comparison uses `crypto/subtle.ConstantTimeCompare`. A rejected request returns `401` and writes a `device_logs` row with `level=error`, `source=auth`, message `Admin authentication failed from <ip>` and fields `{method, path}`.

```json
{ "error": "Missing or invalid credentials", "code": 401 }
```

## Error shape

All handler errors and the Fiber error handler return:

```json
{ "error": "Invalid request body", "code": 400 }
```

## Endpoints

| Method | Path | Auth | Success |
| --- | --- | --- | --- |
| `GET` | `/health` | none | `200 {"status":"ok"}` |
| `GET` | `/docs` | none | `200 text/html` Scalar page |
| `GET` | `/swagger.json` | none | `200` OpenAPI file from `api/docs/swagger.json` |
| `GET` | `/api/v1/admin/devices` | admin | `200` array of Device |
| `POST` | `/api/v1/admin/devices` | admin | `201` Device |
| `GET` | `/api/v1/admin/devices/:id` | admin | `200` Device |
| `DELETE` | `/api/v1/admin/devices/:id` | admin | `204` |
| `GET` | `/api/v1/admin/devices/:id/weather/live` | admin | `200` WeatherReading |
| `GET` | `/api/v1/admin/devices/:id/weather/history` | admin | `200` array of WeatherReading |
| `GET` | `/api/v1/admin/devices/:id/wifi/history` | admin | `200` array of WifiReading |
| `POST` | `/api/v1/admin/devices/:id/commands` | admin | `202` command receipt |
| `GET` | `/api/v1/admin/logs` | admin | `200` `{items,total}` |
| `GET` | `/api/v1/admin/alerts` | admin | `200` `{items,open_count}` |
| `POST` | `/api/v1/admin/alerts/:id/ack` | admin | `204` |
| `GET` | `/api/v1/admin/beacons` | admin | `200` array of DeviceBeacon |
| `GET` | `/api/v1/admin/pings` | admin | `200` array of DevicePing |
| `GET` | `/api/v1/public/current` | none | `200` PublicCurrentResponse, `503` when nothing is stored |
| `GET` | `/api/v1/public/readings?range=` | none | `200` PublicReadingsResponse, `503` when nothing is stored |

The WebSocket endpoint `GET /ws/devices` is documented in [websocket-protocol.md](websocket-protocol.md).

## Device object

```json
{
  "id": "01JGF7Q8Z3K4M5N6P7Q8R9S0T1",
  "device_id": "hall-1",
  "name": "Hall 1",
  "public_key_spki": "MCowBQYDK2VwAyEA...",
  "location": "Diu Hall Roof",
  "status": "active",
  "online": true,
  "created_at": "2026-11-02T08:15:04.120Z",
  "last_seen_at": "2026-12-03T11:24:19.004Z",
  "wifi_rssi_dbm": -63,
  "rtt_ms": 42,
  "free_heap_kb": 184,
  "uptime_sec": 4210,
  "firmware": "1.0.0-fw",
  "ip": "192.168.1.50",
  "ssid": "Tamal",
  "status_at": "2026-12-03T11:24:18.900Z"
}
```

`online` is computed from the in-memory hub (`hub.IsOnline`), not from the database. It is true only while the device has a registered session **and** has sent a frame within `hub.StaleAfter` (45 s). A device that loses power keeps its TCP socket open for minutes without sending a FIN, so silence — not socket closure — is what marks it offline; `ReapStale` then closes the socket on the next 15 s tick, and `POST /devices/:id/commands` returns `503` for it. `rtt_ms` keeps its last measured value, so a client should show it only while `online` is true. All snapshot fields from `wifi_rssi_dbm` to `status_at` are omitted when null. `status` is the registry status (`active` by default) and is independent of `online`.

## Devices

### GET /api/v1/admin/devices

No query parameters. Returns every device ordered by `created_at ASC`.

### POST /api/v1/admin/devices

```json
{
  "device_id": "hall-1",
  "name": "Hall 1",
  "location": "Diu Hall Roof",
  "public_key_spki": "MCowBQYDK2VwAyEA..."
}
```

| Field | Required | Notes |
| --- | --- | --- |
| `device_id` | yes | Stable identity used in WebSocket auth, `UNIQUE`, 50 chars max |
| `name` | yes | Display name |
| `location` | no | Stored as empty string when omitted |
| `public_key_spki` | yes | Base64 DER SubjectPublicKeyInfo for an Ed25519 public key |

The server assigns the ULID `id`. Responses: `201` with the Device, `400 {"error":"device_id, name, and public_key_spki are required"}`, `409 {"error":"Failed to create device (device_id may already exist)"}` for any insert failure including the unique constraint.

### GET /api/v1/admin/devices/:id

`200` Device. `404 {"error":"Device not found"}` when no row has that ULID.

### DELETE /api/v1/admin/devices/:id

Deletes `weather_readings` and `wifi_readings` for the device, then the `devices` row; the schema's `ON DELETE CASCADE` removes logs, beacons, pings and alerts. Returns `204` with an empty body, `404` if the device does not exist.

## Weather and Wi-Fi history

### GET /api/v1/admin/devices/:id/weather/live

Returns the newest `weather_readings` row for the device.

```json
{
  "id": "7b4f0d1c-58a2-4e37-9f60-2c1d3e4f5a6b",
  "device_id": "01JGF7Q8Z3K4M5N6P7Q8R9S0T1",
  "recorded_at": "2026-12-03T11:24:00Z",
  "temperature_c": 23.4,
  "relative_humidity_pct": 51.2,
  "pressure_hpa": 1012.7,
  "light_level": 2840
}
```

`weather_readings.device_id` holds the ULID. Responses: `200`, `404 {"error":"Device not found"}`, `404 {"error":"No live reading exists"}` when the device has no readings.

### GET /api/v1/admin/devices/:id/weather/history

| Query | Required | Format |
| --- | --- | --- |
| `from` | yes | RFC3339 |
| `to` | yes | RFC3339 |

`400 {"error":"Must provide both 'from' and 'to' timestamp parameters"}` when either is missing, `400 {"error":"Invalid timestamp format, must use RFC3339"}` on parse failure, `404` for an unknown device. Returns an array of WeatherReading ordered by `recorded_at ASC`, selected with `recorded_at >= from AND recorded_at < to` (upper bound exclusive).

### GET /api/v1/admin/devices/:id/wifi/history

Same parameters and validation as weather history. Returns `wifi_readings` rows ordered by `recorded_at ASC`:

```json
[
  {
    "id": "c1a2b3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d",
    "device_id": "01JGF7Q8Z3K4M5N6P7Q8R9S0T1",
    "recorded_at": "2026-12-03T11:20:02Z",
    "rssi_dbm": -63,
    "ssid": "Tamal"
  }
]
```

## Commands

### POST /api/v1/admin/devices/:id/commands

```json
{
  "name": "set_telemetry_interval",
  "payload": { "sensors": { "interval_sec": 30 } }
}
```

| Field | Required | Notes |
| --- | --- | --- |
| `name` | yes | `ping`, `reboot`, or `set_telemetry_interval` (`ws.AllowedCommands`) |
| `payload` | no | Raw JSON forwarded to the device unchanged |

Success:

```json
{
  "message": "command sent",
  "command_id": "9f4c1b8e-6a2d-4f70-9c31-2b0a7d5e4c11",
  "name": "ping"
}
```

| Status | Body |
| --- | --- |
| `202` | command receipt above; `command_id` is a fresh UUID |
| `400` | `{"error":"name is required"}`, `{"error":"unknown command"}`, `{"error":"Invalid request body"}` |
| `404` | `{"error":"Device not found"}` |
| `503` | `{"error":"Device offline"}` when the hub has no live session for the ULID |
| `500` | `{"error":"Failed to send command"}` |

The response does not wait for the device. The device's `command_result` frame later produces a `device_logs` row with `fields.command_id`, `fields.ok`, `fields.error`, and `fields.payload` when the device returned one; the admin panel polls that row to correlate acknowledgements.

## Logs

### GET /api/v1/admin/logs

| Query | Required | Default | Notes |
| --- | --- | --- | --- |
| `device_id` | no | – | Exact match on `device_logs.device_id` (ULID) |
| `level` | no | – | Exact match: `debug`, `info`, `warn`, `error` |
| `source` | no | – | Exact match. This repo writes `device` and `auth` from the API, and `device`, `auth`, `internal` from the device simulator; the admin UI offers `device`, `wifi`, `ota`, `auth`, `ingest`, `api` |
| `q` | no | – | Case-insensitive substring match on `message` only (`ILIKE '%q%'`) |
| `limit` | no | `25` | Integer `1..500`; anything else returns `400` |
| `offset` | no | `0` | Integer `>= 0`; anything else returns `400` |

```json
{
  "items": [
    {
      "id": "0a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d",
      "device_id": "01JGF7Q8Z3K4M5N6P7Q8R9S0T1",
      "recorded_at": "2026-12-03T11:24:19Z",
      "level": "info",
      "source": "auth",
      "message": "device online",
      "fields": {
        "device_id": "hall-1",
        "name": "Hall 1",
        "location": "Diu Hall Roof",
        "firmware": "1.0.0-fw"
      }
    }
  ],
  "total": 128
}
```

`total` is `COUNT(*)` with the same filters applied, ignoring `limit`/`offset`. Rows are ordered `recorded_at DESC`. `fields` is always an object, defaulting to `{}` when the column is empty.

Query errors: `400 {"error":"limit must be between 1 and 500"}`, `400 {"error":"offset must be >= 0"}`, `500` for count or select failures.

## Alerts

### GET /api/v1/admin/alerts

| Query | Required | Default | Notes |
| --- | --- | --- | --- |
| `limit` | no | `50` | Values outside `1..500` are ignored and the default is used |
| `offset` | no | `0` | Rows to skip, for pagination; negative values are ignored |
| `acknowledged` | no | no filter | Only the exact strings `true` or `false` apply a filter; other values are ignored |
| `severity` | no | no filter | Exact match on `info`, `warning` or `critical`; any other value filters to nothing |

```json
{
  "items": [
    {
      "id": "f1e2d3c4-b5a6-4978-8a9b-0c1d2e3f4a5b",
      "created_at": "2026-12-03T11:10:00Z",
      "device_id": "01JGF7Q8Z3K4M5N6P7Q8R9S0T1",
      "severity": "critical",
      "title": "Device offline",
      "detail": "Last seen 2026-12-03T11:05:12Z.",
      "acknowledged": false
    }
  ],
  "open_count": 3,
  "total": 12
}
```

`total` counts the rows matching `acknowledged`/`severity`, so a paged client can size its pages; `open_count` counts all unacknowledged alerts regardless of the filters. Ordering is `created_at DESC`, so `limit` + `offset` page newest first. `device_id` is an empty string for fleet-wide alerts.

Alert sources in code:

| Severity | Title | Produced by |
| --- | --- | --- |
| `info` | `Device back online` | WebSocket auth success; the same auth first acknowledges every open `Device offline` alert for that device, so a reconnect closes its own outage |
| `warning` | `Weak Wi-Fi signal` | Status frame whose RSSI crosses below `-75` dBm |
| `critical` | `Device offline` | 60 s sweep for devices with no live session and `last_seen_at` older than 3 minutes |

### POST /api/v1/admin/alerts/:id/ack

Sets `acknowledged = true`. `204` on success. `400 {"error":"Invalid alert id"}` when the path segment is not a UUID. The update is not checked for row count, so an unknown UUID still returns `204`.

## Beacons

### GET /api/v1/admin/beacons

| Query | Required | Default | Notes |
| --- | --- | --- | --- |
| `limit` | no | `30` | Values outside `1..500` are ignored |
| `from` | no | – | RFC3339 lower bound on `recorded_at`; unparsable values are ignored |

Returns an array ordered `recorded_at DESC`:

```json
[
  {
    "id": "a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d",
    "device_id": "01JGF7Q8Z3K4M5N6P7Q8R9S0T1",
    "recorded_at": "2026-12-03T11:24:18Z",
    "wifi_rssi_dbm": -63,
    "free_heap_kb": 184,
    "uptime_sec": 4210,
    "firmware": "1.0.0-fw",
    "ip": "192.168.1.50",
    "ssid": "Tamal"
  }
]
```

The underlying query supports a `device_id` filter, but the handler does not read that parameter, so the API has no per-device beacon filter.

## Pings

### GET /api/v1/admin/pings

| Query | Required | Default | Notes |
| --- | --- | --- | --- |
| `limit` | no | `500` | Values outside `1..5000` are ignored |
| `device_id` | no | – | Exact match on the ULID column |
| `from` | no | – | RFC3339 lower bound on `recorded_at`; unparsable values are ignored |

Returns server-measured RTT samples ordered `recorded_at ASC`:

```json
[
  {
    "id": "b2c3d4e5-f6a7-4b8c-9d0e-1f2a3b4c5d6e",
    "device_id": "01JGF7Q8Z3K4M5N6P7Q8R9S0T1",
    "recorded_at": "2026-12-03T11:24:03Z",
    "latency_ms": 42
  }
]
```

Rows are created from `pong` frames whose round trip the server can time: the probe `id` is matched against the hub's pending probes, and an echoed `ts` only serves as a fallback. A pong with neither is ignored, and a round trip over `hub.MaxProbeRTT` (10 s) is dropped as a buffered frame rather than stored — see [websocket-protocol.md](websocket-protocol.md#ping-and-pong). Both device implementations send pongs only in reply to the server's 15 second probe, so in practice there is at most one sample per device per 15 seconds. Because the query sorts ascending and then limits, a `limit` smaller than the number of samples in the window returns the earliest rows, not the latest.

## Public API

`/api/v1/public` is unauthenticated, `GET` only, and aggregated **across every device with `status = 'active'`** — never per station. The payloads carry no device identifiers, names, locations, IPs, SSIDs or keys, so a station cannot be picked out of them. Handlers live in `api/handlers/public/`, models in `api/models/public.go`, queries in `api/sql/query.sql`.

| Variable | Default | Effect |
| --- | --- | --- |
| `STATION_TZ` | `Asia/Dhaka` | Zone that daily/monthly buckets are cut in and that is reported as `timezone` |
| `PUBLIC_LIVE_WINDOW` | `90m` | How old a station's newest valid value may be for `/current` to count it, judged per metric |
| `PUBLIC_CACHE_TTL` | `30s` | In-process response cache lifetime |

### GET /api/v1/public/current

Plausibility is judged **per metric**, so each metric can come from a different set of stations at a different timestamp. Temperature, humidity and pressure are summarised independently: for each metric, `mean`/`min`/`max` are computed across the contributing stations' newest valid value *for that metric*, and `stations` says how many stations contributed it. A metric nobody can currently measure is an explicit `null` — the key is always present, so a consumer never has to guess which sensor is missing.

A station whose barometer is dead still contributes temperature and humidity, and a station with no usable metric at all is simply not counted in `network.stations_reporting`. When no metric has any live value the response is still `200` but `stale` is `true` and all three metrics plus `recorded_at` are `null`.

```bash
curl -s http://localhost:8000/api/v1/public/current
```

```json
{
  "network": {
    "name": "Weather Station Network",
    "stations": 3,
    "stations_reporting": 2,
    "sensors": ["AHT20", "BMP280"],
    "cadence_minutes": 60,
    "timezone": "Asia/Dhaka"
  },
  "current": {
    "recorded_at": "2026-10-10T10:00:00Z",
    "temperature_c": { "mean": 27.1, "min": 26.8, "max": 27.4, "stations": 2 },
    "relative_humidity_pct": { "mean": 59.2, "min": 58.0, "max": 60.4, "stations": 2 },
    "pressure_hpa": { "mean": 1011.3, "min": 1010.8, "max": 1011.9, "stations": 1 }
  },
  "observing_since": "2026-01-04T06:12:00Z",
  "stale": false,
  "generated_at": "2026-10-10T10:02:11Z"
}
```

Here one of the two reporting stations has a dead barometer, so `pressure_hpa` carries a single station while temperature and humidity carry two. If no station could measure pressure, that field would be `"pressure_hpa": null`.

| Field | Meaning |
| --- | --- |
| `network.stations` | Active device count in the registry |
| `network.stations_reporting` | Stations with at least one valid live metric, so this can be non-zero while a metric is `null` |
| `current.recorded_at` | Newest timestamp among the readings that actually contributed; `null` when stale |
| `current.<metric>.stations` | Stations that contributed that metric, so the three can differ |
| `observing_since` | `min(recorded_at)` over all `weather_readings`, omitted when the table is empty |
| `stale` | `true` when no metric has any live value |

A metric's own newest valid value is used: if a station's latest frame is a read failure, its previous valid value for that metric is used and the other metrics are unaffected (see [Plausibility filter](#plausibility-filter)).

This is a shape change from the earlier payload: `current.stations` is gone (each metric carries its own `stations`), the three metric objects are nullable, and `recorded_at` is always present — `null` when stale instead of omitted.

### GET /api/v1/public/readings

| `range` | Resolution | Window |
| --- | --- | --- |
| `day` | `hourly` | last 24 h |
| `week` (default) | `daily` | last 7 days |
| `month` | `daily` | last 30 days |

Buckets are cut on the **`STATION_TZ` wall clock** (`date_trunc('day'/'hour', recorded_at AT TIME ZONE STATION_TZ)` converted back to `timestamptz`), so a "day" is a local calendar day and not a UTC day. Bucket `start` values are rendered with the station offset; `from`/`to`/`generated_at` stay in UTC. A bucket is omitted only when all three metrics are empty.

```bash
curl -s 'http://localhost:8000/api/v1/public/readings?range=week'
```

```json
{
  "range": "week",
  "resolution": "daily",
  "timezone": "Asia/Dhaka",
  "from": "2026-10-03T10:02:11Z",
  "to": "2026-10-10T10:02:11Z",
  "generated_at": "2026-10-10T10:02:11Z",
  "buckets": [
    {
      "start": "2026-10-04T00:00:00+06:00",
      "temperature": { "mean": 24.4, "min": 19.4, "max": 27.1, "stations": 2, "samples": 900, "rejected": 12 },
      "humidity":    { "mean": 56.2, "min": 44.3, "max": 65.7, "stations": 2, "samples": 903, "rejected": 9 },
      "pressure":    { "mean": 1013.2, "min": 1011.0, "max": 1015.1, "stations": 1, "samples": 899, "rejected": 40 }
    }
  ]
}
```

**Values are means of station means, per metric.** Per bucket, per station, and per metric, the station's own mean is computed first; the published `mean` is the average of those per-station means, so a station sampling every 20 minutes does not outvote one sampling hourly. Two stations with means 20 and 30 publish 25 regardless of 72 versus 24 samples — a flat average over rows would publish 22.5. `min`/`max` stay the extremes over that metric's valid readings, `samples` counts the readings that were aggregated for it, `rejected` counts the ones dropped for it alone and `stations` counts the stations that contributed it. A metric with nothing valid in the bucket is an explicit `null`; the bucket itself is omitted only when all three metrics are null. Numbers are rounded to one decimal.

This is a shape change from the earlier payload: `stations`, `samples` and `rejected` moved from the bucket into each metric (they are now per metric), and the metrics can be `null`. A consumer that read `bucket.stations` should read `bucket.temperature.stations` (and friends) instead.

### Plausibility filter

Sensor read failures are stored as ordinary rows, so the public aggregations drop implausible values before averaging. Each metric is validated **independently**, against its own bounds:

| Field | Bounds | Why |
| --- | --- | --- |
| `temperature_c` | `-40 <= v <= 60` | A failed AHT20 read is stored as `-50` |
| `relative_humidity_pct` | `0 < v <= 100` | The same failure stores `0`; a true 0 % is not meaningful on this hardware, so the bound is exclusive at 0 |
| `pressure_hpa` | `800 <= v <= 1100` | A failing BMP280 reports ~`620` |

- One bad metric never invalidates the other two. A station whose barometer reports `619.8` on every frame still contributes temperature and humidity, `stations_reporting` still counts it, and `pressure_hpa` is simply `null` (or comes from the stations that can measure it).
- A filtered value is dropped from **every** public aggregate for that metric: `/current` uses the station's previous valid value for that metric, and in `/readings` the value is excluded from that metric's `mean`/`min`/`max` and counted only in its `rejected`.
- A station with no valid value for a metric contributes nothing to it — that metric's `stations` does not count it and its readings land in that metric's `rejected`. A bucket where all three metrics are empty is omitted entirely (`buckets` may be shorter than the window).
- The admin endpoints are untouched: `/api/v1/admin/devices/:id/weather/live` and `/weather/history` still return the raw stored rows, sentinels included, because diagnosing a failing sensor needs them.

### Caching and conditional requests

Both endpoints send `Cache-Control: public, max-age=60` and a weak `ETag` derived from the newest reading time used (plus the `range` for `/readings`). Repeat the request with the validator to get a bodyless `304`:

```bash
etag=$(curl -sI http://localhost:8000/api/v1/public/current | awk -F': ' 'tolower($1)=="etag"{print $2}' | tr -d '\r')
curl -s -o /dev/null -w '%{http_code}\n' -H "If-None-Match: $etag" http://localhost:8000/api/v1/public/current
```

Responses are also cached in process for `PUBLIC_CACHE_TTL` (keyed by endpoint plus `range`), so a 304 or a repeated `200` can be served without touching Postgres. `Vary: Accept-Encoding` is set and the public group is gzip-compressed, so request `Accept-Encoding: gzip` for the larger readings payload.

### Rate limit

120 requests per minute per IP, fixed window, counted in process memory (the API is single-instance — device sessions live in memory for the same reason). Over the limit:

```json
{ "error": "Rate limit exceeded", "code": 429 }
```

### Status codes

| Code | When |
| --- | --- |
| `200` | Aggregated payload (`stale: true` is still a `200`) |
| `304` | `If-None-Match` matched the current validator |
| `400` | Invalid `range`, or `STATION_TZ` is not a resolvable zone |
| `405` | Anything other than `GET` |
| `429` | Rate limit exceeded |
| `503` | No active stations, or no readings stored yet |

Errors keep the shared shape `{ "error": "...", "code": <int> }`, and CORS applies exactly as it does for `/api/v1/admin` (preflight `OPTIONS` returns `204` with `Access-Control-Allow-Origin`).
