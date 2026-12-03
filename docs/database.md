# Database

Schema: `api/sql/schema.sql`. Queries: `api/sql/query.sql`, compiled by sqlc into `api/database/` (see `api/sqlc.yaml`). Connection and schema application: `api/database/database.go`.

PostgreSQL only. `api/database/database.go` executes the whole schema file on startup; when the `timescaledb` extension is installed it also converts `weather_readings` into a hypertable on `recorded_at`, otherwise it logs a skip message.

```mermaid
erDiagram
    devices ||--o{ weather_readings : "device_id"
    devices ||--o{ wifi_readings : "device_id"
    devices |o--o{ device_logs : "device_id"
    devices ||--o{ device_beacons : "device_id"
    devices ||--o{ device_pings : "device_id"
    devices |o--o{ fleet_alerts : "device_id"
```

## Identity columns

Two identifiers are in play:

| Column | Type | Meaning |
| --- | --- | --- |
| `devices.id` | `varchar(26)` | ULID primary key, assigned by the API on device creation |
| `devices.device_id` | `varchar(50)` | Human/stable identity, `UNIQUE`; this is what a device signs during WebSocket auth |

Every child table's `device_id` column stores the **ULID**, not the human string.

## devices

One row per registered node. Live status fields are upserted in place; they are a snapshot, not a series.

| Column | Type | Default / constraint | Purpose |
| --- | --- | --- | --- |
| `id` | `varchar(26)` | primary key | ULID assigned by the API |
| `device_id` | `varchar(50)` | not null, unique | Identity used in the WebSocket `auth` frame |
| `name` | `text` | not null | Display name |
| `public_key_spki` | `text` | not null | Base64 DER SPKI Ed25519 public key |
| `location` | `text` | not null, `''` | Free-text location |
| `status` | `text` | not null, `active` | Registry status; auth requires `active` |
| `created_at` | `timestamptz` | not null, `NOW()` | Registration time |
| `last_seen_at` | `timestamptz` | null | Set on auth, telemetry, log, status and pong |
| `wifi_rssi_dbm` | `integer` | null | Snapshot from the last status frame carrying RSSI |
| `rtt_ms` | `integer` | null | Last server-measured application RTT |
| `free_heap_kb` | `integer` | null | Snapshot |
| `uptime_sec` | `integer` | null | Snapshot |
| `firmware` | `text` | null | Snapshot |
| `ip` | `text` | null | Snapshot |
| `ssid` | `text` | null | Snapshot |
| `status_at` | `timestamptz` | null | When the snapshot was last written |

Writers: `CreateDevice`, `UpdateDeviceStatus` (COALESCE per field), `UpdateDeviceRTT`, `UpdateDeviceLastSeen`, `DeleteDevice`.

## weather_readings

Telemetry samples from `telemetry` frames.

| Column | Type | Default / constraint | Purpose |
| --- | --- | --- | --- |
| `recorded_at` | `timestamptz` | not null | Device timestamp, or server ingest time when the frame omits it |
| `id` | `uuid` | not null, `gen_random_uuid()` | Row id |
| `device_id` | `varchar(26)` | not null, references `devices(id)` `ON DELETE CASCADE` | Owning device ULID |
| `temperature_c` | `double precision` | not null | Temperature |
| `relative_humidity_pct` | `double precision` | not null | Relative humidity |
| `pressure_hpa` | `double precision` | not null | Pressure |
| `light_level` | `integer` | not null | Raw light level |

Primary key: `(recorded_at, id)`. There is no index on `device_id`, so per-device range queries use the `recorded_at` prefix of the primary key or a scan.

Used by `/weather/live` (`ORDER BY recorded_at DESC LIMIT 1`) and `/weather/history` (`recorded_at >= from AND < to`).

## wifi_readings

RSSI history, appended from `status` frames that include `wifi_rssi_dbm`.

| Column | Type | Default / constraint | Purpose |
| --- | --- | --- | --- |
| `recorded_at` | `timestamptz` | not null | Server time at ingest |
| `id` | `uuid` | not null, `gen_random_uuid()` | Row id |
| `device_id` | `varchar(26)` | not null, references `devices(id)` `ON DELETE CASCADE` | Owning device ULID |
| `rssi_dbm` | `integer` | not null | Reported RSSI |
| `ssid` | `text` | not null, `''` | SSID from the same frame, empty when absent |

Primary key: `(recorded_at, id)`. Index: `wifi_readings_device_id_recorded_at_idx (device_id, recorded_at DESC)`.

## device_logs

Device and fleet log lines; the admin Logs page reads this table.

| Column | Type | Default / constraint | Purpose |
| --- | --- | --- | --- |
| `id` | `uuid` | not null, `gen_random_uuid()` | Row id |
| `recorded_at` | `timestamptz` | not null, `NOW()` | Device timestamp or server ingest time |
| `device_id` | `varchar(26)` | null, references `devices(id)` `ON DELETE CASCADE` | Null for fleet-wide entries such as admin auth failures |
| `level` | `text` | not null | `debug`, `info`, `warn`, `error` |
| `source` | `text` | not null, `device` | `device`, `auth`, `internal`, or any string the device sends |
| `message` | `text` | not null | Log text |
| `fields` | `jsonb` | not null, `{}` | Structured context |

Primary key: `(recorded_at, id)`. Index: `device_logs_device_id_recorded_at_idx (device_id, recorded_at DESC)`.

Writers:

| Writer | `source` | Example |
| --- | --- | --- |
| `log` frame handler | frame value, default `device` | `device online` from the firmware after auth |
| `command_result` handler | `device` | `Command <id> executed successfully` with `fields.command_id`, `ok`, `error`, and `payload` when the device returned one |
| `ws` auth failure | `auth` | `WS auth signature verification failed` |
| admin auth middleware | `auth` | `Admin authentication failed from <ip>` |

## device_beacons

Snapshot history: one row per `status` frame, even when the frame carries no fields.

| Column | Type | Default / constraint | Purpose |
| --- | --- | --- | --- |
| `recorded_at` | `timestamptz` | not null, `NOW()` | Ingest time |
| `id` | `uuid` | not null, `gen_random_uuid()` | Row id |
| `device_id` | `varchar(26)` | not null, references `devices(id)` `ON DELETE CASCADE` | Owning device ULID |
| `wifi_rssi_dbm` | `integer` | null | Copied from the frame |
| `free_heap_kb` | `integer` | null | Copied from the frame |
| `uptime_sec` | `integer` | null | Copied from the frame |
| `firmware` | `text` | null | Copied from the frame |
| `ip` | `text` | null | Copied from the frame |
| `ssid` | `text` | null | Copied from the frame |

Primary key: `(recorded_at, id)`. Indexes: `device_beacons_recorded_at_idx (recorded_at DESC)`, `device_beacons_device_id_recorded_at_idx (device_id, recorded_at DESC)`.

## device_pings

Server-measured RTT samples, one per accepted `pong` frame. A probe is timed from when the server sent it, and a round trip over 10 s is discarded instead of stored ([websocket-protocol.md](websocket-protocol.md#ping-and-pong)).

| Column | Type | Default / constraint | Purpose |
| --- | --- | --- | --- |
| `recorded_at` | `timestamptz` | not null, `NOW()` | Ingest time |
| `id` | `uuid` | not null, `gen_random_uuid()` | Row id |
| `device_id` | `varchar(26)` | not null, references `devices(id)` `ON DELETE CASCADE` | Owning device ULID |
| `latency_ms` | `integer` | not null | Server-measured round trip, at most 10 000 ms |

Primary key: `(recorded_at, id)`. Index: `device_pings_recorded_at_idx (recorded_at DESC)`.

## fleet_alerts

| Column | Type | Default / constraint | Purpose |
| --- | --- | --- | --- |
| `id` | `uuid` | not null, `gen_random_uuid()` | Alert id used by the ack endpoint |
| `created_at` | `timestamptz` | not null, `NOW()` | Creation time |
| `device_id` | `varchar(26)` | null, references `devices(id)` `ON DELETE CASCADE` | Null for fleet-wide alerts |
| `severity` | `text` | not null | `info`, `warning`, `critical` in current code |
| `title` | `text` | not null | Short label |
| `detail` | `text` | not null, `''` | Explanation |
| `acknowledged` | `boolean` | not null, `false` | Set by `POST /alerts/:id/ack`, and by the auto-resolve below |

Indexes: `fleet_alerts_created_at_idx (created_at DESC)`, `fleet_alerts_open_idx (acknowledged, created_at DESC)`.

Deduplication: the offline sweep skips a device that already has an unacknowledged alert whose title is `Device offline`.

Auto-resolve: a successful WebSocket auth acknowledges every open alert for that device whose title is `Device offline` (`ResolveOpenFleetAlerts`), immediately before it inserts the `Device back online` entry. A reconnect therefore closes its own outage instead of leaving a resolved alert in the open list.

## Retention

`api/main.go` runs a retention task at startup and then every 24 hours with a 30-day cutoff (`now - 30*24h`) for samples, and two cutoffs for alerts:

| Table | Pruned |
| --- | --- |
| `device_logs` | yes |
| `device_beacons` | yes |
| `device_pings` | yes |
| `weather_readings` | no |
| `wifi_readings` | no |
| `fleet_alerts` | yes |
| `devices` | no |

Deletion is `WHERE recorded_at < cutoff`. `fleet_alerts` is pruned by `created_at` with two windows: acknowledged rows older than 30 days, and still-unacknowledged rows older than 90 days (`DeleteOldAcknowledgedAlerts`, `DeleteOldOpenAlerts`). Weather and Wi-Fi readings therefore grow without bound and must be pruned externally if that matters.

## Schema lifecycle

There is no migration version table and no separate migration command. On every API start, `ConnectDB`:

1. Runs a pre-schema `DO $$ ... $$` block: makes `device_logs.device_id` nullable when it is still `NOT NULL`, and drops `weather_readings` plus `devices` when `devices` has no `device_id` column (pre-ULID schema).
2. Executes `schema.sql`, whose statements are `CREATE TABLE IF NOT EXISTS` / `CREATE INDEX IF NOT EXISTS`.
3. Runs a post-schema `DO $$ ... $$` block that patches older databases: renames `credential_hash` to `public_key_spki`, adds `location`, the snapshot columns, and `ssid` when missing.
4. Best-effort creates the `weather_readings` hypertable when TimescaleDB is present.
5. Calls `pool.Reset()` to drop cached prepared statements, which otherwise fail with SQLSTATE `0A000` after DDL. The pool also uses `QueryExecModeSimpleProtocol` for the same reason.

Column additions to an existing database are not automated beyond those `DO` blocks; adding a table is handled by `IF NOT EXISTS`, adding a column to an existing table is not.
