# WebSocket protocol

Device-facing protocol served at `GET /ws/devices` on the API port. Sources: `api/ws/protocol.go`, `api/ws/handler.go`, `api/ws/crypto.go`, `api/hub/hub.go`.

- Transport: WebSocket, text frames, one JSON object per frame.
- Non-upgrade HTTP requests to `/ws/devices` receive `426 Upgrade Required`.
- The server sends a challenge immediately on connect; the device must then identify itself with an `auth` frame before sending data frames. The server sends the challenge either way, so firmware that still signs is unaffected.
- **Ingest authentication is off by default** (`INGEST_REQUIRE_AUTH` unset or `false`): the `auth` frame only names the device and its `signature` is ignored, as are the nonce and its expiry. Any peer that knows an active `device_id` can therefore post readings as that device. Set `INGEST_REQUIRE_AUTH=true` to go back to verifying the signature (see [Ingest authentication](#ingest-authentication)).
- All frame types are the `type` field of a flat JSON object.

## Handshake

```mermaid
sequenceDiagram
    participant D as Device
    participant S as API server
    participant DB as Postgres
    D->>S: GET /ws/devices, Upgrade websocket
    S->>D: challenge nonce, expires_at
    Note over D: sign the canonical auth message with Ed25519
    D->>S: auth device_id (and signature when required)
    S->>DB: SELECT * FROM devices WHERE device_id = $1
    DB->>S: row
    S->>S: require status active; verify signature only if INGEST_REQUIRE_AUTH
    S->>S: hub.Register, closing any previous session
    S->>DB: UPDATE last_seen_at, INSERT info alert
    Note over D,S: connection is authenticated, data frames accepted
```

### Challenge

Server to device, sent as the first frame. `nonce` is 32 random bytes from `crypto/rand`, encoded base64url without padding (43 characters). `expires_at` is `now + 60s` in UTC.

```json
{
  "type": "challenge",
  "nonce": "q3J8s0V1m2Xz9Kp4Tb7Yw6Nc5Ra8Ld1Ef2Gh3Ij4Kk5",
  "expires_at": "2026-12-03T11:23:33.482119Z"
}
```

### Ingest authentication

`INGEST_REQUIRE_AUTH` (env, default `false`) decides what the `auth` frame has to prove:

| `INGEST_REQUIRE_AUTH` | `auth` frame | What is checked |
| --- | --- | --- |
| `false` (default) | `{"type":"auth","device_id":"hall-1"}` | that `device_id` exists and `status = 'active'`. The signature, the nonce and `expires_at` are ignored |
| `true` | `{"type":"auth","device_id":"hall-1","signature":"..."}` | the same, plus an Ed25519 signature over `v1|<device_id>|<nonce>` from `devices.public_key_spki`, inside the challenge's 60 s window |

With the switch off there is no shared secret, no key and no signature on the ingest path: identification is a plain claim, so treat it as trusted only for a network you control. Anything that can reach `/ws/devices` can write readings, beacons, Wi-Fi samples and log lines under any active `device_id`, and will close that device's live session when it connects (one session per device).

### Auth

```json
{
  "type": "auth",
  "device_id": "hall-1",
  "signature": "CzBVep/E6Q4zWH2ix+wRNluApcrvFDleg6jN8hc8YYar0PUaP2SJrtP4HUJnjLHW+yBFao+02f4jSG2St9wBJg=="
}
```

| Field | Meaning |
| --- | --- |
| `device_id` | `devices.device_id` (the registered string identity, max 50 chars), not the ULID primary key. Required |
| `signature` | Base64 (standard alphabet, with padding) of the raw 64-byte Ed25519 signature. Required only when `INGEST_REQUIRE_AUTH=true` |

Canonical signed bytes, from `ws.CanonicalAuthMessage`:

```text
v1|<device_id>|<nonce>
```

The stored public key is `devices.public_key_spki`: base64 of the DER SubjectPublicKeyInfo for an Ed25519 key. The server parses it with `x509.ParsePKIXPublicKey` and verifies with `ed25519.Verify`.

Auth outcomes:

| Condition | Server response | Connection |
| --- | --- | --- |
| Device found, `status = 'active'`, signature valid | none; registration proceeds | stays open, authenticated |
| `device_id` unknown | `{"type":"error","message":"unknown device"}` | closed |
| `status != 'active'` | `{"type":"error","message":"device not active"}` | closed |
| Signature invalid (`INGEST_REQUIRE_AUTH=true`) | `{"type":"error","message":"auth failed"}` plus a fleet log entry (`level=error`, `source=auth`) | closed |
| Challenge past `expires_at` (`INGEST_REQUIRE_AUTH=true`) | `{"type":"error","message":"challenge expired"}` | closed |
| Empty `device_id`, or no `signature` while `INGEST_REQUIRE_AUTH=true` | `{"type":"error","message":"invalid auth frame"}` | stays open |
| Second auth frame | `{"type":"error","message":"already authenticated"}` | stays open |

On success the server also:

1. Registers the connection in the hub. A new connection for the same device closes the previous one.
2. Sets `devices.last_seen_at = NOW()`.
3. Inserts a `fleet_alerts` row: `severity=info`, `title=Device back online`, `detail=<device name> reconnected and authenticated.` — or `... reconnected with ingest authentication disabled.` when `INGEST_REQUIRE_AUTH` is off, so the join says which policy applied.

## Frame types

| `type` | Direction | Authenticated session required | Persisted as |
| --- | --- | --- | --- |
| `challenge` | server → device | no | not persisted |
| `auth` | device → server | no | side effects only |
| `telemetry` | device → server | yes | `weather_readings` row |
| `status` | device → server | yes | `devices` snapshot, `device_beacons` row, optional `wifi_readings` row, optional alert |
| `log` | device → server | yes | `device_logs` row |
| `command` | server → device | n/a | not persisted |
| `command_result` | device → server | yes | `device_logs` row |
| `ping` | both | no | not persisted |
| `pong` | both | server stores RTT for authenticated sessions | `device_pings` row (server-measured only) |
| `error` | both | n/a | not persisted |

Unrecognised `type`: `{"type":"error","message":"unknown type"}`, connection stays open.
Malformed JSON: `{"type":"error","message":"invalid json"}`, connection stays open.

## telemetry

```json
{
  "type": "telemetry",
  "recorded_at": "2026-12-03T11:22:30Z",
  "temperature_c": 23.4,
  "relative_humidity_pct": 51.2,
  "pressure_hpa": 1012.7,
  "light_level": 2840
}
```

| Field | Type | Required | Notes |
| --- | --- | --- | --- |
| `recorded_at` | RFC3339 timestamp | no | Omitted or zero → server sets `time.Now().UTC()` |
| `temperature_c` | number | yes in practice | Missing → Go zero value `0` is stored |
| `relative_humidity_pct` | number | yes in practice | Missing → `0` |
| `pressure_hpa` | number | yes in practice | Missing → `0` |
| `light_level` | integer | yes in practice | Missing → `0` |

Server behaviour: inserts into `weather_readings` (the row's `device_id` column holds the ULID primary key), then updates `last_seen_at`. No range validation is applied. Insert failure replies `{"type":"error","message":"failed to save telemetry"}`.

The firmware omits `recorded_at` entirely; the Go device simulator includes it.

## status

```json
{
  "type": "status",
  "wifi_rssi_dbm": -63,
  "free_heap_kb": 184,
  "uptime_sec": 4210,
  "firmware": "1.0.0-fw",
  "ip": "192.168.1.50",
  "ssid": "Tamal"
}
```

Every field after `type` is optional. The server behaviour:

1. Upserts the `devices` live snapshot. Omitted or empty fields keep their existing column value (`COALESCE`); `status_at` and `last_seen_at` are set to `NOW()`.
2. Always inserts a `device_beacons` row with whichever values were present; `recorded_at` defaults to database `NOW()`. A status frame with no optional fields still produces a beacon row.
3. If `wifi_rssi_dbm` is present, appends a `wifi_readings` row timestamped by the server and carrying `ssid` (empty string when absent).
4. If `wifi_rssi_dbm` is below `-75` and the previously stored value was not already below `-75`, inserts a `fleet_alerts` row: `severity=warning`, `title=Weak Wi-Fi signal`, detail naming the reported RSSI and the threshold.

`rtt_ms` is never accepted from the device; it is written only by the server's pong handling.

Failure to update the snapshot replies `{"type":"error","message":"failed to save status"}`. Beacon or sample insert failures are logged server-side and do not fail the frame.

## log

```json
{
  "type": "log",
  "recorded_at": "2026-12-03T11:22:31Z",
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
```

| Field | Type | Required | Notes |
| --- | --- | --- | --- |
| `recorded_at` | RFC3339 timestamp | no | Omitted or zero → server time |
| `level` | string | no | Only `debug`, `info`, `warn`, `error` are kept; anything else becomes `info` |
| `source` | string | no | Defaults to `device` |
| `message` | string | yes | Empty → `{"type":"error","message":"invalid log frame"}` |
| `fields` | JSON object | no | Defaults to `{}` |

Stored in `device_logs`. Insert failure replies `{"type":"error","message":"failed to save log"}`.

## command

Server to device. Created only by `POST /api/v1/admin/devices/{id}/commands`.

```json
{
  "type": "command",
  "id": "9f4c1b8e-6a2d-4f70-9c31-2b0a7d5e4c11",
  "name": "set_telemetry_interval",
  "payload": {
    "sensors": { "interval_sec": 30 },
    "internal": { "interval_sec": 60 }
  }
}
```

| Field | Notes |
| --- | --- |
| `id` | UUID v4 generated per request, returned to the admin client as `command_id` |
| `name` | One of `ping`, `reboot`, `set_telemetry_interval` (`ws.AllowedCommands`) |
| `payload` | Raw JSON passed through from the admin request; omitted when the request had none |

The device must answer with `command_result`. The API does not track outstanding commands or time them out.

## command_result

```json
{
  "type": "command_result",
  "id": "9f4c1b8e-6a2d-4f70-9c31-2b0a7d5e4c11",
  "ok": true,
  "payload": {
    "sensors_interval_sec": 30,
    "internal_interval_sec": 60
  }
}
```

```json
{
  "type": "command_result",
  "id": "3d1a9c40-58b2-4c6f-a9d0-1f2e3d4c5b6a",
  "ok": false,
  "error": "unknown command"
}
```

Server behaviour: no reply frame. Writes one `device_logs` row with `source=device` and `fields` `{"command_id": "...", "ok": true|false, "error": "..."}`; when the frame carries a non-empty `payload`, that JSON is stored under `fields.payload` as well.

| `ok` | Log level | Message |
| --- | --- | --- |
| `true` | `info` | `Command <id> executed successfully` |
| `false` | `error` | `Command <id> failed: <error>` |

A non-empty `payload` is persisted inside the log entry's `fields`, so a `rtt_ms` or other device output survives for the admin UI. If the frame cannot be parsed, the raw JSON is written to the server log only.

## ping and pong

Application-level RTT probe, not ICMP. Both frame types share `PingPongFrame`.

Server-initiated ping, every 15 seconds to every connected device:

```json
{
  "type": "ping",
  "id": "rtt-1764050550000",
  "ts": 1764050550000,
  "rtt_ms": 42
}
```

| Field | Meaning |
| --- | --- |
| `id` | `rtt-<unix milliseconds>` for server probes; preserved by the device in its pong |
| `ts` | Unix milliseconds when the server sent the ping |
| `rtt_ms` | Previous server-measured RTT for this device, omitted until a first measurement exists |

Device echo:

```json
{ "type": "pong", "id": "rtt-1764050550000", "ts": 1764050550000 }
```

On `pong` from an authenticated session, the server:

1. Times its own probe: the `id` of every sent ping is recorded in the hub, and the pong consumes that entry, so `rtt = now - sent_at`. This is the measurement used in practice, and it does not depend on the device echoing `ts` or on clock sync.
2. Falls back to `rtt = now_ms - ts` only when the `id` matches no pending probe (for example a device-initiated keepalive). A `pong` with neither a pending probe nor a non-zero `ts` is ignored, and negative values are ignored.
3. Rejects the sample when the round trip exceeds `hub.MaxProbeRTT` (10 s): that pong sat in a socket buffer while the device was unreachable, so it measures downtime, not latency. The probe entry is consumed and nothing is stored.
4. Clamps the value to `math.MaxInt32`.
5. Stores it in the hub's per-device RTT map.
6. Writes `devices.rtt_ms`, `devices.status_at = NOW()`, `devices.last_seen_at = NOW()`.
7. Inserts a `device_pings` row with `latency_ms = rtt`.

The next ping carries the stored value back in `rtt_ms`, so the device can display the server's measurement. The firmware stores it when `0 < rtt_ms < 100000`, ages it out after 60 s, and renders `PING <n> ms` (or `PING disconnected` / `PING unauthenticated`) on its NETWORK screen; it also returns `rtt_ms` in the payload of a `ping` command result. A probe with no pong produces no ping row.

Devices must echo `ts` as a 64-bit number. Firmware that stores it in a 32-bit `long` serialises `ts: 0`; the server keeps working because the probe `id` is timed server-side.

Device-initiated keepalive ping (the Go device simulator sends one every 30 seconds):

```json
{ "type": "ping", "id": "keepalive-1764050530000", "ts": 1764050530000 }
```

The server answers `{"type":"pong","id":"...","ts":...}` echoing both fields and measures nothing. `ping` is accepted before authentication; `pong` from an unauthenticated session is ignored.

## error

```json
{ "type": "error", "message": "not authenticated" }
```

Messages emitted by the handler:

| Message | Cause |
| --- | --- |
| `invalid json` | Envelope is not valid JSON |
| `unknown type` | `type` not in the table above |
| `already authenticated` | Second `auth` frame on the same connection |
| `challenge expired` | `auth` after the 60 second TTL |
| `invalid auth frame` | Missing or unparsable `device_id` / `signature` |
| `unknown device` | No `devices` row with that `device_id` |
| `device not active` | `devices.status` is not `active` |
| `auth failed` | Signature verification failed |
| `not authenticated` | Data frame sent before successful auth |
| `invalid telemetry` / `failed to save telemetry` | Telemetry decode or insert failure |
| `invalid log frame` / `failed to save log` | Log decode or insert failure |
| `invalid status frame` / `failed to save status` | Status decode or snapshot update failure |

The device also receives `error` frames for `not authenticated` on `command_result`.

## Session notes

- Authentication is required for `telemetry`, `status`, `log`, `command_result`; each returns `not authenticated` otherwise and the connection stays open.
- The handler sets no read or write deadline and no message size limit. Liveness is inferred from inbound frames: `hub.Conn.Touch` stamps every frame the device sends, including pongs, and a session that stays silent for `hub.StaleAfter` (45 s, three probe rounds) is reported offline and closed by `hub.ReapStale`, which runs on the 15 s probe tick. Socket closure alone is not enough, because a powered-off device leaves its TCP connection half-open for minutes. Every device must therefore answer server pings: that is what keeps the session alive.
- Command results, auth failures and command outcomes are recorded in `device_logs`, which the admin Logs page reads.
- Both device implementations reconnect with a 3 second delay and re-authenticate against a fresh challenge.
