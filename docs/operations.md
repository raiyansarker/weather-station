# Operations

## Requirements

- Go, matching `api/go.mod` (`go 1.27.0`).
- PostgreSQL reachable through `DATABASE_URL`; the schema calls `gen_random_uuid()`.
- Node/npm for the two front-end packages.
- PlatformIO for firmware builds.
- Optional: TimescaleDB, used only when the extension is installed.
- Optional: `sqlc` to regenerate `api/database/` from `api/sql/query.sql`.

## Environment variables

Read by `api/config/config.go` from the process environment, after loading `ENV_FILE` (default `.env`) with godotenv. A missing `.env` is fine when the variables are already set.

| Variable | Required | Default | Purpose |
| --- | --- | --- | --- |
| `ADMIN_MASTER_PASSWORD` | yes | – | Admin API credential. The process exits with `config: ADMIN_MASTER_PASSWORD is required` when empty |
| `PORT` | no | `8000` | HTTP and WebSocket listen port |
| `CORS_ALLOW_ORIGINS` | no | `*` | Comma-separated allow-list; empty becomes `*` |
| `DATABASE_URL` | no | `postgres://postgres:postgres@localhost:5432/weather_station?sslmode=disable` | Postgres DSN |
| `ENV_FILE` | no | `.env` | Alternate env file path |
| `STATION_TZ` | no | `Asia/Dhaka` | IANA zone for the public API's daily/monthly buckets; an unresolvable value stops startup |
| `PUBLIC_LIVE_WINDOW` | no | `90m` | Go duration; how old a station's newest reading may be to count in `/api/v1/public/current` |
| `PUBLIC_CACHE_TTL` | no | `30s` | Go duration; in-process cache lifetime for public responses |
| `INGEST_REQUIRE_AUTH` | no | `false` | Verify the Ed25519 signature on the device WebSocket's `auth` frame. Off means any peer that knows an active `device_id` can ingest as that device. A value that is not a boolean stops startup |

```bash
# api/.env
ADMIN_MASTER_PASSWORD=change-me
PORT=8000
CORS_ALLOW_ORIGINS=*
DATABASE_URL=postgres://postgres:postgres@localhost:5432/weather_station?sslmode=disable
STATION_TZ=Asia/Dhaka
PUBLIC_LIVE_WINDOW=90m
PUBLIC_CACHE_TTL=30s
INGEST_REQUIRE_AUTH=false
```

CORS allows methods `GET,POST,PUT,PATCH,DELETE,OPTIONS` and headers `Origin,Content-Type,Accept,Authorization,X-Api-Key`.

## Running the API

```bash
cd api
go run .
```

The working directory matters for two file paths:

- `sql/schema.sql` (or `api/sql/schema.sql`) is searched by `findSchemaPath`, so starting from `api/` or from the repository root both work.
- `./docs/swagger.json` is passed to `app.Static` as a relative path, so the `/docs` page only loads its spec when the process runs from `api/`.

Startup sequence:

| Step | Effect |
| --- | --- |
| `config.Load` | Reads env/`.env`; exits if the master password is empty |
| `database.ConnectDB` | Opens the pgx pool in simple-protocol mode, runs legacy `DO` blocks, executes `schema.sql`, tries the Timescale hypertable, resets the pool |
| Route registration | `/health`, `/swagger.json`, `/docs`, `/ws/devices`, `/api/v1/admin/*` |
| Goroutines | RTT probe plus stale-session reaper (15 s), offline sweep (60 s), retention (immediately, then 24 h) |
| `app.Listen` | Blocks; `log.Fatal` on listen error |

There is no graceful shutdown handler: the process runs until it is killed, and the deferred pool close only runs if `Listen` returns.

A prebuilt `api/api-server` binary (Mach-O arm64) is present in the working tree but gitignored; running it uses the same config and requires the same working directory for `./docs/swagger.json`.

### Single-instance assumption

Connected device sessions and the last RTT values live in process memory (`api/hub`). `online` flags, command delivery and the RTT probe all read that in-memory map. Nothing shares hub state between processes, so running several API instances makes a device visible as online on only the instance that holds its socket, and `POST /commands` returns `503 Device offline` on any other instance. A session also counts as offline once it has sent no frame for 45 seconds, whatever the socket state.

## Database

- The schema is applied on every start from `api/sql/schema.sql`; there is no migration table, no migration command, and no down path. See [database.md](database.md).
- Existing databases get a small set of `DO` block upgrades (legacy column renames, nullable `device_logs.device_id`, added snapshot columns). New columns are not added automatically.
- TimescaleDB: when the extension exists, `weather_readings` is converted to a hypertable on `recorded_at`; otherwise the API logs `Timescale hypertable setup skipped: ...` and continues with a plain table.

### Query code generation

`api/sqlc.yaml` targets `api/sql/schema.sql` + `api/sql/query.sql` and writes package `database` into `api/database/` (`pgx/v5`, JSON tags, no prepared queries). The generated files carry the sqlc version header (`v1.31.1`). Regenerate from `api/`:

```bash
sqlc generate
```

## Retention

Runs immediately at startup and then every 24 hours. Deletes rows older than 30 days (`now - 720h`) from `device_logs`, `device_beacons` and `device_pings`, logging counts when non-zero. `fleet_alerts` is pruned too, on `created_at`: acknowledged rows after 30 days, still-open rows after 90 days. `weather_readings` and `wifi_readings` are not pruned.

## Health and API docs

| Route | Behaviour |
| --- | --- |
| `GET /health` | `200 {"status":"ok"}`, no database check, no auth |
| `GET /docs` | Scalar API reference HTML, `theme: halloween`, `layout: modern`, loading `@scalar/api-reference` from jsDelivr |
| `GET /swagger.json` | Static file `api/docs/swagger.json` |

The OpenAPI file covers `/health`, device list/create/get/delete, live weather, weather history and commands. It has no entries for `/ws/devices`, Wi-Fi history, logs, alerts (list or ack), beacons or pings, although those routes are implemented.

## Admin panel

```bash
cd admin
npm install
npm run dev      # http://localhost:5173
npm run build    # dist/
```

The dev server proxies `/api` and `/health` to `http://localhost:8000`, but the panel itself calls the absolute base URL stored in Setup, so the proxy is only relevant when the base URL is relative. First run redirects to `/setup`: enter the API base URL and `ADMIN_MASTER_PASSWORD`, which are persisted in `localStorage` under `weather-admin-auth`.

## Viewer

```bash
cd viewer
npm install
npm run dev      # vite --port 3000
npm run build    # dist/
```

Public display page. It reads the API's unauthenticated, aggregated routes (`/api/v1/public/current` and `/api/v1/public/readings`), so it needs no credential but does need the API reachable; see [api.md](api.md#public-api). `vite.config.ts` declares port `5174`, but the `dev` script passes `--port 3000`, which wins.

## Device simulator

`demo-device/` is the prod device tooling / device simulator: a Go program that speaks the real device protocol against any API.

```bash
cd demo-device
go run . -config config.yaml
```

`-config` defaults to `config.yaml` in the working directory. The file uses the same shape as the firmware config (`device`, `wifi`, `api.websocket_url`, `api.auth.private_key_pkcs8`, `telemetry` groups). The simulator parses YAML at runtime, unlike the firmware. It dials the URL, waits for the challenge, signs it, sends an `auth` frame, then emits telemetry and status on the configured intervals, a keepalive `ping` every 30 seconds, a `device online` log after auth, and handles `ping`, `reboot` and `set_telemetry_interval` commands. It reconnects after 3 seconds when a session ends and exits cleanly on SIGINT.

The `demo-device/config.yaml` in the working tree (gitignored) points at `ws://localhost:8000/ws/devices` and uses device ID `hall-1`, so that device must be registered with the matching public key before the simulator can authenticate.

## Firmware

```bash
cd firmware
pio run
pio run -t upload
```

Builds regenerate `src/config_generated.h` from `data/config.yaml`; a missing key or invalid PKCS8 key fails the build. See [firmware.md](firmware.md).

## Logs to watch

| Source | Line | Meaning |
| --- | --- | --- |
| API stdout | `Database schemas migrated successfully` | Schema applied |
| API stdout | `Timescale hypertable setup skipped: ...` | Extension absent or creation failed |
| API stdout | `retention: deleted N old ...` | Retention removed log/beacon/ping rows |
| API stdout | `retention: deleted N acknowledged alerts` | Alert retention removed resolved or expired alerts |
| API stdout | `hub: reaped N stale session(s)` | Device sessions stopped answering probes and were closed |
| API stdout | `ws: insert telemetry <ULID>: ...` | Telemetry write failed for a connected device |
| API stdout | `ws: insert beacon <ULID>: ...` | Beacon write failed |
| API stdout | `fleetlog: insert <source>/<level>: ...` | Server-side log write failed |
| Database | `device_logs` rows with `source = auth` | Device online/disconnecting entries, WS signature failures, admin auth failures |
| Database | `fleet_alerts` rows | Reconnects, weak RSSI, offline devices |

The API has no metrics endpoint and no structured log format; Fiber's logger middleware prints one line per request and everything else uses `log.Printf`.

## Troubleshooting

| Symptom | Cause and check |
| --- | --- |
| A device is powered but shows Offline | The session only stays live while frames arrive: the server probes every 15 s and drops a session silent for 45 s. Check that the firmware answers `ping` with `pong` ([websocket-protocol.md](websocket-protocol.md#ping-and-pong)); a build that ignores pings is reaped after three probe rounds |
| A device shows Online right after losing power | Expected for up to 45 s. A powered-off board sends no FIN, so TCP keeps the socket open and only the missing `pong`s give it away |
| `Device offline` alert arrives after the chip already flipped | By design: the status flips at 45 s, the 60 s sweep raises the alert once `last_seen_at` is older than 3 minutes |
| Latency shows `timeout` or `—` while the device is online | No valid sample yet. Round trips over 10 s are discarded, so a device that was unreachable and only answers buffered probes produces no ping row until it answers a fresh one |
| Commands return `503 Device offline` | The hub has no live session for that ULID — wrong instance, or the device is silent past 45 s ([api.md](api.md#device-object)) |
