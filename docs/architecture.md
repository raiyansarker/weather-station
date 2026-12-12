# Architecture

| Component | Path | Stack | Role |
| --- | --- | --- | --- |
| Firmware | `firmware/` | C++ / Arduino on ESP32, PlatformIO | Reads a compiled-in config, connects over WebSocket, authenticates with Ed25519, streams telemetry/status/logs, renders an OLED UI, executes commands |
| API | `api/` | Go, Fiber v2, pgx v5, sqlc-generated queries | Terminates device WebSockets, persists readings, serves the admin REST API and the public aggregated API, runs the in-memory device hub |
| Postgres | external | PostgreSQL | Stores devices, readings, logs, beacons, pings, alerts |
| Admin panel | `admin/` | React 19, Vite, MUI 7, TanStack Query | Browser SPA that polls the admin REST API |
| Viewer | `viewer/` | React 19, Vite, Tailwind 4 | Public display page; reads the aggregated, unauthenticated `/api/v1/public/*` routes |
| Device simulator | `demo-device/` | Go, gorilla/websocket, yaml.v3 | Prod device tooling / device simulator: speaks the real device protocol from a `config.yaml` |

## Data flow

```mermaid
flowchart LR
    fw["ESP32 firmware"] -->|"telemetry, status, log, command_result, pong"| api["Go API + device hub"]
    sim["Device simulator"] -->|"same frame types"| api
    api -->|"challenge, command, ping"| fw
    api -->|"pgx pool"| pg[("PostgreSQL")]
    admin["React admin panel"] -->|"REST, X-Api-Key or Bearer"| api
    viewer["React viewer"] -->|"GET /api/v1/public/*: no auth, no device identifiers"| api
```

The firmware and the device simulator are outbound-only clients. The API's WebSocket endpoint is `GET /ws/devices`; there is no inbound port on the device.

## Connection lifecycle

```mermaid
sequenceDiagram
    participant D as Device
    participant A as API
    participant P as Postgres
    D->>A: GET /ws/devices upgrade
    A->>D: challenge with nonce and expires_at
    D->>A: auth with device_id (and Ed25519 signature when required)
    A->>P: SELECT device by device_id
    A->>A: verify Ed25519 signature only if INGEST_REQUIRE_AUTH
    A->>A: hub.Register
    A->>P: UPDATE last_seen_at, INSERT fleet_alerts info
    D->>A: telemetry, status, log frames
    A->>P: INSERT readings, upsert snapshot, INSERT logs
    A->>D: ping every 15 seconds
    D->>A: pong echoing ts
    A->>P: UPDATE devices.rtt_ms, INSERT device_pings
```

Protocol details, frame schemas and error handling: [websocket-protocol.md](websocket-protocol.md).

## Ports

| Service | Port | Source |
| --- | --- | --- |
| API HTTP + WebSocket | `PORT`, default `8000` | `api/config/config.go` |
| API `/ws/devices` | same port as API | `api/main.go` |
| Postgres | `5432` in the default DSN | `api/config/config.go` |
| Admin dev server | `5173` | `admin/vite.config.ts` |
| Admin dev proxy | `/api` and `/health` → `http://localhost:8000` | `admin/vite.config.ts` |
| Viewer dev server | `3000` via `bun run dev` (`vite --port 3000`); `vite.config.ts` declares `5174` | `viewer/package.json`, `viewer/vite.config.ts` |
| Device WebSocket | `80` for `ws://`, `443` for `wss://`, or the explicit port in the URL | `firmware/scripts/gen_config.py` |

The firmware derives host, port, path and TLS flag from `api.websocket_url` at build time; no port is hardcoded in the C++ sources.

## Identity and trust boundaries

- A device is registered by the admin panel with a stable string `device_id` (max 50 chars) and a base64 SPKI Ed25519 public key. The API assigns a ULID primary key (`devices.id`) that all stored rows reference.
- **Ingest authentication is relaxed by default** (`INGEST_REQUIRE_AUTH=false`): the WebSocket `auth` frame only names the device, so any peer that can reach `/ws/devices` may ingest as any active `device_id`. Set `INGEST_REQUIRE_AUTH=true` to require a signature again.
- When it is required, WebSocket auth signs the exact string `v1|<device_id>|<nonce>`. The nonce is 32 random bytes, base64url without padding, valid for 60 seconds.
- Only devices with `devices.status = 'active'` may authenticate, signed or not.
- Admin REST requests carry `ADMIN_MASTER_PASSWORD` either as `X-Api-Key` or as `Authorization: Bearer`. The comparison is constant time.
- `/health`, `/swagger.json` and `/docs` are unauthenticated.
- One live session per device: registering a new connection closes the previous one (`api/hub/hub.go`).

## Background loops

Started in `api/main.go`:

| Loop | Interval | Action |
| --- | --- | --- |
| RTT probe | 15 s | `hub.ReapStale` closes and forgets sessions silent for longer than `hub.StaleAfter` (45 s), then `hub.ProbeRTT` sends an application-level `ping` to every connected device |
| Offline sweep | 60 s | Creates `critical` / `Device offline` alerts for devices offline longer than 3 minutes, skipping devices that already have an open alert with that title |
| Retention | 24 h, first run at startup | Deletes `device_logs`, `device_beacons`, `device_pings` older than 30 days, acknowledged `fleet_alerts` older than 30 days and open alerts older than 90 days |

Online status is `hub.IsOnline`: a registered session that has sent a frame within `hub.StaleAfter`. A device that loses power without closing the socket — it never sends a FIN — is reported offline after three unanswered probe rounds instead of waiting for TCP to give up.

See [operations.md](operations.md) for the retention boundary and [database.md](database.md) for what is not pruned.

## Deployment

What the repository contains:

- API: a Go `main` package in `api/` plus a prebuilt binary in the working tree, `api/api-server` (Mach-O arm64, gitignored). It reads `.env` or `ENV_FILE`, applies `api/sql/schema.sql` on startup, then listens on `PORT`.
- Admin: a Vite build in `admin/dist` (present in the working tree, gitignored). It is not served by Fiber; it fetches the API base URL configured in the browser.
- Viewer: a Vite build in `viewer/dist` (present in the working tree, gitignored); it is served by any static host and depends only on the public HTTP API, not on credentials.
- Firmware: flashed with PlatformIO to `esp32doit-devkit-v1`.
- Device simulator: a Go program run from `demo-device/`, pointed at any API WebSocket URL by its `config.yaml`.

What the repository does not contain: no Dockerfile, no CI workflow, no process manager or hosted-platform manifest, and no static-file route in Fiber for the admin or viewer builds. Hosting and TLS termination are outside this repo.

The production device config present in the working tree at `firmware/data/config.yaml` (gitignored) targets `https://api.weather.raiyansarker.com` with `wss://api.weather.raiyansarker.com/ws/devices` on port 443; the generated header beside it sets `CONFIG_WS_TLS = true`.

## Timestamps

Devices are not required to have a clock. Telemetry and log frames without `recorded_at` are timestamped by the API at ingest (`time.Now().UTC()`). The firmware never sets `recorded_at`; the Go device simulator does.
