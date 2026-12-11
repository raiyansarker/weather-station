# Weather Station

ESP32 weather station with an authenticated WebSocket uplink, a Go API, PostgreSQL storage, and two React front-ends. Devices push telemetry over WebSocket; the API persists it and exposes an admin REST API that the browser panel polls.

```mermaid
flowchart LR
    fw["ESP32 firmware"] -->|"WebSocket: telemetry, status, log, pong"| api["Go API + device hub"]
    sim["Device simulator"] -->|"same protocol"| api
    api -->|"pgx pool"| db[("PostgreSQL")]
    admin["Admin panel"] -->|"REST + master key"| api
    viewer["Viewer: static sample data, no API calls"]
```

## Documentation

| Document | Contents |
| --- | --- |
| [docs/architecture.md](docs/architecture.md) | Components, data flow, ports, trust boundaries, background loops, deployment |
| [docs/websocket-protocol.md](docs/websocket-protocol.md) | Device handshake, Ed25519 auth, every frame type with examples, RTT measurement, timestamps |
| [docs/api.md](docs/api.md) | Admin REST endpoints: methods, auth, query parameters, response shapes |
| [docs/database.md](docs/database.md) | Tables, columns, indexes, writers, 30-day retention, schema lifecycle |
| [docs/firmware.md](docs/firmware.md) | Build and flash, build-time config generation, key derivation, reconnects, OLED screens |
| [docs/admin-panel.md](docs/admin-panel.md) | Pages, data shown, polling intervals, alert and command handling |
| [docs/operations.md](docs/operations.md) | Environment variables, running the API and front-ends, migrations, retention, health checks |

## Repository layout

| Path | Stack | Role |
| --- | --- | --- |
| `firmware/` | C++ / PlatformIO on ESP32 | Device firmware: config at build time, WebSocket uplink, OLED UI |
| `api/` | Go, Fiber v2, pgx, sqlc | Device WebSocket endpoint, admin REST API, retention and alert loops |
| `api/sql/` | PostgreSQL | `schema.sql` applied at startup, `query.sql` for sqlc |
| `admin/` | React, Vite, MUI, TanStack Query | Authenticated admin panel |
| `viewer/` | React, Vite, Tailwind | Static public display page |
| `demo-device/` | Go | Prod device tooling / device simulator speaking the device protocol |
| `docs/` | Markdown | The documentation above |

## Quick start

```bash
# API (needs ADMIN_MASTER_PASSWORD and a reachable Postgres)
cd api && go run .

# Admin panel
cd admin && npm install && npm run dev

# Device simulator
cd demo-device && go run . -config config.yaml

# Firmware
cd firmware && pio run && pio run -t upload
```

## Current state

- Firmware reads an AHT20 (temperature, humidity) and a BMP280 (pressure) over I2C; a board without them falls back to the old synthetic curve for the OLED only, telemetry frames are held back until the sensors are live, and `light_level` is always `0` because no light sensor is fitted.
- The viewer renders fixed sample data and makes no API requests.
- The API serves `/health`, `/docs`, `/swagger.json`, `/ws/devices` and `/api/v1/admin/*`; it does not serve the front-end bundles.
- Device sessions live in API process memory, so the API expects a single instance.
