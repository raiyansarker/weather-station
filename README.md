# Weather Station

ESP32 weather station with an authenticated WebSocket uplink, a Go API, PostgreSQL storage, and two React front-ends. Devices push telemetry over WebSocket; the API persists it and exposes an admin REST API that the browser panel polls.

```mermaid
flowchart LR
    fw["ESP32 firmware"] -->|"WebSocket: telemetry, status, log, pong"| api["Go API + device hub"]
    sim["Device simulator"] -->|"same protocol"| api
    api -->|"pgx pool"| db[("PostgreSQL")]
    admin["Admin panel"] -->|"REST + master key"| api
    viewer["Public viewer"] -->|"GET /api/v1/public/*: no auth, aggregated"| api
```

## Documentation

| Document | Contents |
| --- | --- |
| [docs/architecture.md](docs/architecture.md) | Components, data flow, ports, trust boundaries, background loops, deployment |
| [docs/websocket-protocol.md](docs/websocket-protocol.md) | Device handshake, Ed25519 auth, every frame type with examples, RTT measurement, timestamps |
| [docs/api.md](docs/api.md) | Admin REST endpoints plus the public aggregated API: methods, auth, query parameters, response shapes |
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
| `viewer/` | React, Vite, Tailwind | Public display page, reads the aggregated public API |
| `demo-device/` | Go | Prod device tooling / device simulator speaking the device protocol |
| `docs/` | Markdown | The documentation above |

## Quick start

```bash
# API (needs ADMIN_MASTER_PASSWORD and a reachable Postgres)
cd api && go run .

# Public viewer (bun only)
cd viewer && bun install && bun run dev

# Admin panel
cd admin && npm install && npm run dev

# Device simulator
cd demo-device && go run . -config config.yaml

# Firmware
cd firmware && pio run && pio run -t upload
```

## Status LEDs

Four lamps on the device show how far the uplink has got, so a board on a roof can be diagnosed without a serial console. Exactly one lamp is lit at a time, and the rungs are checked in order — the first failing one wins.

| LED | Pattern | Meaning |
| --- | --- | --- |
| red | solid | no Wi-Fi |
| orange | blink, 500 ms | Wi-Fi up, WebSocket down or reconnecting |
| yellow | solid | WebSocket open, not authenticated yet (challenge unanswered or signature rejected) |
| yellow | blink, 150 ms | authenticated, but no live sensor readings — telemetry is held back until the AHT20 and BMP280 answer |
| green | solid | authenticated, sensors live, telemetry flowing |

Orange versus yellow blink is the distinction worth remembering: the link is either still coming up, or it is up and the device simply has no real measurements to send.

Pins are set in `firmware/src/config.h` (`config.example.h` is the tracked template):

| Colour | GPIO |
| --- | --- |
| red | 25 |
| orange | 26 |
| yellow | 27 |
| green | 32 |

Each LED is wired anode to the GPIO through a series resistor (330–470 Ω) and cathode to GND, i.e. active high; set `LED_ACTIVE_HIGH` to `false` for the opposite wiring. Those pins are chosen to stay clear of the I2C bus (21/22), the serial console (1/3), SPI flash (6–11), the input-only pins (34–39) and the boot strapping pins (0/2/15). A board with no LEDs builds unchanged with `-DLEDS_ENABLED=0` in the `build_flags` of `firmware/platformio.ini`, which turns every call into a no-op.

## Current state

- Firmware reads an AHT20 (temperature, humidity) and a BMP280 (pressure) over I2C; a board without them falls back to the old synthetic curve for the OLED only, telemetry frames are held back until the sensors are live, and `light_level` is always `0` because no light sensor is fitted.
- The viewer reads the unauthenticated, network-aggregated `/api/v1/public/*` endpoints: it gets no device identifiers and needs no admin key, and the API does the aggregation (mean of per-station means) rather than the page.
- The API serves `/health`, `/docs`, `/swagger.json`, `/ws/devices`, `/api/v1/admin/*` and the public, unauthenticated `/api/v1/public/*`; it does not serve the front-end bundles.
- Device sessions live in API process memory, so the API expects a single instance.
