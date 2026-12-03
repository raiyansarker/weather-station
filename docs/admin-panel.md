# Admin panel

`admin/` — React 19 SPA built with Vite, Material UI 7 and MUI X Charts, TanStack Query for data fetching, React Router 7 for routes, `@legendapp/state` for local persisted settings.

```bash
cd admin
npm install
npm run dev      # http://localhost:5173, proxies /api and /health to http://localhost:8000
npm run build    # static bundle in dist/
```

The API does not serve this bundle; the panel talks to whatever base URL is configured in Setup.

## Connection setup and routes

`Setup` stores `{ apiBaseUrl, apiKey }` in `localStorage` under `weather-admin-auth`. Every request sends `Authorization: Bearer <apiKey>`; the default base URL is `http://localhost:8000`. The API key is `ADMIN_MASTER_PASSWORD` ([api.md](api.md#authentication)).

When either field is empty, all routes redirect to `/setup` (`RequireSetup`). Routes:

| Path | Page |
| --- | --- |
| `/setup` | Setup |
| `/` | Dashboard |
| `/devices` | Devices |
| `/devices/:deviceId` | Device detail, `:deviceId` is the ULID |
| `/logs` | Logs, accepts `?device=<ULID>` |
| `/alerts` | Alerts, fleet-wide list with status/severity filters and pagination |
| `/history` | History, accepts `?device=<ULID>` |
| `/settings` | Settings |
| `*` | redirect to `/` |

## Polling

TanStack Query defaults: `staleTime` 5 s, `retry` 1, refetch on window focus. Per-query intervals from `admin/src/api/hooks.ts`:

| Constant | Interval | Used by |
| --- | --- | --- |
| `REFRESH_DEVICES_MS` | 5 s | Device list, device detail, beacons |
| `REFRESH_LIVE_MS` | 5 s | Live weather, pings |
| `REFRESH_LOGS_MS` | 10 s | Logs, alerts (dashboard card and alerts page) |
| `REFRESH_HISTORY_MS` | 60 s | Weather history, Wi-Fi history (also the `staleTime`) |

There is no WebSocket or SSE feed in the panel; everything is polling against the REST API.

## Dashboard

Data: `GET /devices` (5 s), `GET /alerts?acknowledged=false&limit=5` (10 s), `GET /beacons?limit=30` (5 s), `GET /pings?from=<now-30m>&limit=500` (5 s), `GET /weather/history` for up to 3 devices over 12 hours (60 s).

| Element | Content |
| --- | --- |
| Devices online | `online/total`, subtitle shows the offline count |
| Avg ping | Mean of the last 30 minutes of `device_pings.latency_ms`, labelled as application-level RTT |
| Open alerts | `open_count` from the alerts response |
| Beacon issues | `offline + weak`, where weak is a beacon RSSI at or below the threshold |
| Temperature chart | 12 hour series for the first 3 devices in the list |
| Ping latency chart | 30 minute series for every device, one `[timestamp, ms]` point per sample; the window slides every 60 s |
| Open alerts list | The 5 newest unacknowledged alerts with an `Ack` action; a footer counts the rest (`<n> more open alerts not shown`), and `View all` opens `/alerts` |
| Recent beacons | Six newest of the 30 fetched beacons, with online/weak/offline status |

Alert acknowledgement calls `POST /alerts/:id/ack` and invalidates the `['alerts']` query on success. The list refreshes on the next 10 s poll.

## Devices

Data: `GET /devices` (5 s). Client-side search across name, `device_id`, ULID, location, firmware and IP, plus an online/offline filter. The table shows name, identity, location, status, latency, Wi-Fi RSSI, firmware and last seen, with a row action menu.

Status is the API's `online` flag, so a device flips to Offline once it has been silent for 45 s ([api.md](api.md#device-object)); the latency cell then reads `timeout` instead of the last stored `rtt_ms`, and `Ping now` / `Reboot` are disabled. The latency turns red at `settings.highPingMs` (100 ms) while the device is online.

Row actions:

| Action | Effect |
| --- | --- |
| Open | Navigate to `/devices/:id` |
| View logs | `/logs?device=<ULID>` |
| View history | `/history?device=<ULID>` |
| Ping now | `POST /devices/:id/commands` with `{"name":"ping"}`; disabled while offline |
| Reboot | `POST /devices/:id/commands` with `{"name":"reboot"}`; disabled while offline; opens a device log dialog |
| Remove | Confirmation dialog, then `DELETE /devices/:id` |

Command acknowledgements are polled from the log table, not pushed: after sending, the page calls `GET /logs?device_id=<ULID>&q=<command_id>&limit=5` every 200 ms for up to 10 s. A single toast reports the outcome: `PING <n> ms · <device>` for a success (the round trip the API measured between writing the command and receiving its result, stored as `fields.command_rtt_ms`), `PING failed · <error> · <device>`, or `PING no ack after 10 s · <device>`. No intermediate "sent / waiting for ack" toast is shown. The device `payload` is stored under `fields.payload`.

### Add device

`Add device` opens a two-step drawer:

1. Form: device ID, display name, location, Wi-Fi SSID and password, and two telemetry groups (sensors, internal), each with an enable switch and an interval of 5–3600 seconds; at least one group must be enabled.
2. On submit, the panel generates an Ed25519 key pair with Web Crypto, calls `POST /api/v1/admin/devices` with `public_key_spki`, then shows a generated `config.yaml` that embeds the matching `private_key_pkcs8` and the WebSocket URL derived from the configured API base URL. Copy or download, then flash the device.

The private key exists only in that generated file; it is not stored by the API or the panel.

## Device detail

Data: `GET /devices/:id` (5 s), `GET /devices/:id/weather/live` (5 s), `GET /weather/history` and `GET /wifi/history` over the last 12 hours (60 s).

| Element | Content |
| --- | --- |
| Header | Name, online chip, `device_id`, location, actions |
| Stats | Latency (`timeout` when offline), Wi-Fi signal with SSID hint, uptime, firmware, last seen with latest temperature/humidity hint |
| Climate chart | Temperature and humidity over 12 hours, live reading appended to the series |
| Wi-Fi chart | `wifi_readings` RSSI samples over 12 hours, hidden when empty |
| Facts | IP, SSID, Wi-Fi RSSI, RTT, firmware, uptime, location, registry status, last seen, created |

Actions: `Ping`, `Reboot` (both disabled while offline), `Logs`, `History`, `Remove`.

## History

Data: `GET /devices` (5 s) plus `GET /devices/:id/weather/history` per selected device (60 s). Device selector defaults to `all`, which charts up to 6 devices; ranges are 12 hours, 24 hours (default) and 7 days.

Displays a temperature chart, a searchable table of readings (id, device, time, temperature, humidity, pressure, light) with 25/50/100 rows per page, and a detail sheet with the raw reading on row click. Temperature and pressure columns follow the units chosen in Settings.

## Alerts

Data: `GET /alerts` (10 s) with `acknowledged`, `severity`, `limit` and `offset`; the device list is fetched too, to resolve ULIDs to names.

| Element | Content |
| --- | --- |
| Status filter | `Open` (default), `Acknowledged`, `All statuses`, sent as `acknowledged=true/false` and omitted for all |
| Severity filter | `all`, `info`, `warning`, `critical` |
| Open counter | `open_count` from the response, independent of the active filters, tinted `warning` while it is above zero |
| Table | Time, severity chip, title with its detail line, device link (or `fleet` for fleet-wide alerts), and either an `Ack` action or an `acknowledged` chip |
| Pagination | 25/50/100 rows per page over the response `total`; changing a filter resets to page 1 |

Acknowledging calls `POST /alerts/:id/ack`, invalidates `['alerts']` and shows a toast; the row leaves the `Open` filter on the next refetch. `Device offline` alerts are also cleared by the device itself: a successful WebSocket auth acknowledges them, so an outage does not stay open after the device reconnects ([database.md](database.md#fleet_alerts)).

## Logs

Data: `GET /logs` with `device_id`, `level`, `source`, `q`, `limit` (= rows per page) and `offset`, refreshed every 10 s. Filters: search text (`q`), level (all/error/warn/info/debug), source (all/device/wifi/ota/auth/ingest/api), device (all/registered devices). The table shows time, level chip, source, device link and event message; a row opens a detail sheet. Pagination uses the response `total`.

## Settings

Display preferences only: temperature unit (Celsius/Fahrenheit) and pressure unit (hPa/inHg). They live in panel state for the session and are not sent to the API or persisted to local storage. Other defaults in `admin/src/data/settings.ts` (ping interval, beacon thresholds, notifications, timezone, and similar) exist in the type but are not editable on this page.

## Setup

Form for API base URL and admin key. Saving rewrites the persisted auth object, then validates by calling `GET /api/v1/admin/devices`; on failure the previous values are restored and the error shown. With a valid key and no prior configuration, the panel navigates to `/devices`.
