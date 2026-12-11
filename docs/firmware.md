# Firmware

ESP32 Arduino firmware in `firmware/`. PlatformIO environment `esp32doit-devkit-v1` (`firmware/platformio.ini`): platform `espressif32`, framework `arduino`, upload speed `115200`, build flag `-DARDUINOJSON_USE_LONG_LONG=1`.

Dependencies:

| Dependency | Source |
| --- | --- |
| U8g2 | `olikraus/U8g2` |
| ArduinoJson | `bblanchon/ArduinoJson`, built with `-DARDUINOJSON_USE_LONG_LONG=1` (a millisecond timestamp needs 64 bits) |
| WebSockets | `links2004/WebSockets` |
| SparkFun AHT20 | `sparkfun/SparkFun Qwiic Humidity AHT20`, temperature and humidity |
| Adafruit BMP280 | `adafruit/Adafruit BMP280 Library`, barometric pressure |
| TweetNaCl | vendored at `firmware/lib/tweetnacl` |

## Build and flash

```bash
cd firmware
pio run                 # compile; runs the config generator first
pio run -t upload       # compile and flash over serial
```

`extra_scripts = pre:scripts/gen_config.py` makes the config generator a build-time prerequisite: every compile regenerates the header, and a config error aborts the build with a `gen_config:` message.

There is no filesystem upload step in the current sources. The comment in `src/config.h` that mentions `pio run -t uploadfs` is stale: no SPIFFS/LittleFS code exists, and nothing reads `config.yaml` at runtime.

## Config generation

`firmware/data/config.yaml` → `firmware/src/config_generated.h`, at build time only.

```mermaid
flowchart LR
    yaml["data/config.yaml"] --> gen["scripts/gen_config.py"]
    gen --> hdr["src/config_generated.h"]
    hdr --> fw["firmware compile"]
```

The script uses its own line-oriented reader, not a YAML library: comments after `#` are stripped, `key: value` pairs are flattened to `section.key`, indented nested keys become `outer.inner.key`, and surrounding quotes are removed. If a key is missing the build fails with `gen_config: missing <key> in data/config.yaml`.

Required keys:

| Key | Used for |
| --- | --- |
| `device.id` | `CONFIG_DEVICE_ID`, the identity signed at auth |
| `device.name` | `CONFIG_NAME` |
| `device.location` | `CONFIG_LOCATION` |
| `wifi.ssid` | `CONFIG_WIFI_SSID` |
| `wifi.password` | `CONFIG_WIFI_PASS` |
| `api.websocket_url` | Split into `CONFIG_WS_HOST`, `CONFIG_WS_PORT`, `CONFIG_WS_PATH`, `CONFIG_WS_TLS` |
| `api.auth.private_key_pkcs8` | Base64 PKCS8 Ed25519 private key; only the 32-byte seed is used |

Optional keys, with defaults:

| Key | Default | Notes |
| --- | --- | --- |
| `telemetry.sensors.enabled` | `true` | Gates `telemetry` frames |
| `telemetry.sensors.interval_sec` | `60` | Clamped to a minimum of 5 |
| `telemetry.internal.enabled` | `true` | Gates `status` frames |
| `telemetry.internal.interval_sec` | `60` | Clamped to a minimum of 5 |

URL handling: `wss://` sets `CONFIG_WS_TLS = true` and defaults the port to `443`; `ws://` uses `80`; an explicit `host:port` overrides the default; a missing path becomes `/`.

Example (`firmware/config.example.yaml`):

```yaml
device:
  id: hall-1
  name: "Hall 1"
  location: "Diu Hall Roof"

wifi:
  ssid: YOUR_WIFI_NAME
  password: YOUR_WIFI_PASSWORD

api:
  websocket_url: ws://192.168.1.10:8000/ws/devices
  auth:
    private_key_pkcs8: MC4CAQAwBQYDK2VwBCIEI...paste-the-base64-pkcs8-here

telemetry:
  sensors:
    enabled: true
    interval_sec: 60
  internal:
    enabled: true
    interval_sec: 60
```

Generated header contents:

```c
static const char CONFIG_DEVICE_ID[];
static const char CONFIG_NAME[];
static const char CONFIG_LOCATION[];
static const char CONFIG_WIFI_SSID[];
static const char CONFIG_WIFI_PASS[];
static const char CONFIG_WS_HOST[];
static const uint16_t CONFIG_WS_PORT;
static const char CONFIG_WS_PATH[];
static const bool CONFIG_WS_TLS;
static const uint8_t CONFIG_SEED[32];
static const bool CONFIG_SENSORS_ENABLED;
static const unsigned CONFIG_SENSORS_INTERVAL_SEC;
static const bool CONFIG_INTERNAL_ENABLED;
static const unsigned CONFIG_INTERNAL_INTERVAL_SEC;
```

`src/config_generated.h` and `data/` are gitignored. `src/config.h` (I2C pins SDA 22 / SCL 21, display timing constants) is a separate hand-written header, also gitignored; `src/config.example.h` is the tracked template. The generated header contains the Wi-Fi password and the Ed25519 seed in plain text, so it must stay out of version control.

Runtime effect: `main.cpp` copies every `CONFIG_*` value into a `DeviceConfig` struct once in `setup()`. No YAML parser or filesystem access is linked in.

## Ed25519 key pair from the PKCS8 seed

The generator validates the decoded key: it must be exactly 48 bytes and start with the fixed Ed25519 PKCS8 v1 prefix `302e020100300506032b657004220420`; the trailing 32 bytes become `CONFIG_SEED`. Any other length or prefix fails the build with `gen_config: private_key_pkcs8 is not an Ed25519 PKCS8 key`.

At boot, `uplinkBegin` expands the seed with TweetNaCl:

```cpp
crypto_sign_seed_keypair(publicKey, privateKey, cfg->seed);
```

`randombytes` for TweetNaCl is backed by `esp_random()`. The key pair therefore depends only on the configured seed, and it is regenerated on every boot rather than stored in NVS.

Signing (in `sendAuth`):

1. Build the exact byte string `v1|<device_id>|<nonce>` into a fixed 128-byte buffer using `CONFIG_DEVICE_ID` and the challenge nonce. `crypto_sign` writes `len + 64` bytes, and the nonce arrives from the network unchecked, so a message that does not fit is refused with `auth: canonical message of <n> bytes does not fit, not authenticating` instead of overrunning the stack. Today's longest message is 94 bytes (`3 + 47 + 1 + 43`).
2. `crypto_sign` with the derived secret key, into a buffer sized from that message buffer plus the 64-byte signature.
3. base64-encode the first 64 bytes with `mbedtls_base64_encode`.
4. Send `{"type":"auth","device_id":...,"signature":...}`.

The public key is never transmitted by the device; the server compares against the key registered for that `device_id`.

## Registering the device public key

The API must hold the matching SPKI public key before the device can authenticate. Two paths exist:

- Admin panel, `Devices → Add device`: generates an Ed25519 pair with Web Crypto (`generateEd25519KeyPair` in `admin/src/deviceConfig.ts`), calls `POST /api/v1/admin/devices` with `public_key_spki`, then produces a downloadable `config.yaml` whose `api.auth.private_key_pkcs8` is the matching base64 PKCS8 private key.
- Directly: `POST /api/v1/admin/devices` with `device_id`, `name`, `public_key_spki`; see [api.md](api.md).

The firmware has no HTTP client and performs no registration of its own.

## Connection behaviour

| Event | Firmware action |
| --- | --- |
| Boot | `WiFi.mode(WIFI_STA)`, `WiFi.begin(ssid, pass)`, WebSocket `begin`/`beginSSL` with the compiled host, port and path |
| Wi-Fi dropped (`WL_IDLE_STATUS` / `WL_DISCONNECTED`) | Retries `WiFi.begin` no more than once every 15 s |
| Wi-Fi reconnected | Resets the telemetry and status timers; the screen rotation keeps running from wherever it is and the `NETWORK` screen switches back to RSSI, IP and ping |
| WebSocket closed | Library reconnects every 3 s (`setReconnectInterval(3000)`) |
| WebSocket opened | `authenticated = false`; waits for a new `challenge`, then signs and authenticates again |
| WebSocket disconnected | `authenticated = false`, last measured RTT cleared to `-1` |

Telemetry and status frames are only emitted while `authenticated` is true; `pong` replies are sent even before authentication. Telemetry uses the sensors interval, status uses the internal interval; both timers are reset when Wi-Fi comes up, so the first frames after authentication go out as soon as `millis()` exceeds the interval.

## Sensors

The station reads an AHT20 + BMP280 breakout: temperature and humidity from the AHT20, barometric pressure from the BMP280. Both sit on the same I2C bus as the display and are started by `readingsBegin()` from `setup()`.

| Pin on the breakout | ESP32 |
| --- | --- |
| `VIN` / `VCC` | `3V3` |
| `GND` | `GND` |
| `SDA` | `GPIO22` (`I2C_SDA`) |
| `SCL` | `GPIO21` (`I2C_SCL`) |

| Sensor | Address | Register level |
| --- | --- | --- |
| AHT20 | `0x38` | `AHT20` from SparkFun's Qwiic library, driven with a deadline |
| BMP280 | `0x76`, probed first, then `0x77` | `Adafruit_BMP280` |

`readings.cpp` caches the values and refreshes them at most every `SENSOR_READ_MS = 2000` ms; the getters the screens and the telemetry path use never touch the bus. A field whose sensor never answered keeps showing the synthetic curve from `millis()`, so a board with nothing fitted still shows something plausible, and a sensor that answered once then fails keeps its last good value instead of jumping to the curve. `setup()` logs what was found: `sensors: aht20=ok bmp280=missing`, plus `i2c: aht20 status byte 0x..` when the AHT20 does not start, and an `i2c: scan ...` line listing every address that answers on the shared bus (nothing between 0x08 and 0x77 means the bus itself, not the driver, is the problem).

The AHT20 is read through SparkFun's Qwiic library, but not through its convenience getters: `getTemperature()` and `getHumidity()` each trigger their own measurement behind an unbounded `while (isBusy())`, which is the same class of hang that got the Adafruit driver removed. `readAhtFrame()` in `readings.cpp` drives the sequence instead — `available()` triggers one measurement, the wait is capped at `AHT20_WAIT_MS = 120` ms, and both values then come out of that same frame, because `readData()` marks them fresh so the getters do not measure again. The library's own `begin()` is already bounded (100 ms) and pings the address twice before giving up.

The synthetic curve is panel-only. `readingsAllReal()` is true only when all three values came from the hardware and the newest fully real read is younger than `SENSOR_STALE_MS = 15000` ms, and `sendTelemetry` returns early otherwise: the API stores a missing field as `0`, so a synthesized number would be persisted as if it had been measured. The Serial log says `telemetry: held back, no real sensor readings yet` and `telemetry: sending, sensors are live` on the transitions.

A read also has to be physically plausible before it is cached, so a bus fault cannot masquerade as weather (`plausible.h`). Six zero bytes are a *valid* AHT20 reply, and the AHT10/20 transfer function `raw * 200 / 0x100000 - 50` turns them into exactly `-50.0` °C with `0.0` % RH — the offset of the formula is also its floor. A BMP280 whose calibration registers read back as `0xFF`, which is what an absent chip that still latches its address gives, reports roughly `620` hPa the same way, and a `0` hPa is the driver's own divide-by-zero answer. Accepted: temperature `-40…60` °C, humidity `>0…100` %, pressure `800…1100` hPa — the same bounds the public API applies in its `is_valid` predicate, so anything the firmware sends is also something the API keeps. An AHT20 frame is judged as a whole, because data byte 3 carries four bits of each field and a partly zeroed frame cannot be split into a good half and a bad half. A rejected read is discarded rather than cached: the field keeps its previous good value, `readingsAllReal()` goes stale after 15 s, and "SENSORS not real" turns the status LED yellow. The Serial log has one line per state change: `sensors: aht20 frame rejected t=-50.0 h=0.0`, `sensors: bmp280 pressure rejected 620.0 hPa`, and `... plausible again`.

No light sensor is fitted, so `light_level` is always `0`.

## Telemetry content

`sendTelemetry` in `uplink.cpp` sends the cached sensor readings from `readings.cpp`, rounded to one decimal, and only while `readingsAllReal()` holds. `status` fields are real device properties (`WiFi.RSSI()`, `ESP.getFreeHeap()`, `millis()`, `WiFi.localIP()`, configured SSID) plus the constant firmware version.

Telemetry frames carry no `recorded_at`, and the firmware has no NTP client and no RTC use. All persistence timestamps are assigned by the API.

## OLED screens

Display: SH1106 128x64 graphical OLED on I2C (`Wire.begin(22, 21)`) driven by U8g2 (`U8G2_SH1106_128X64_NONAME_F_HW_I2C`). Rendering lives in `display_oled.cpp`; screen content is built as a `UiPage` in `screens.cpp`.

| Screen | Rows |
| --- | --- |
| `SENSORS` | Temperature large, `HUM <n> %`, `PRS <n> hPa` |
| `NETWORK` | SSID, RSSI in dBm large with the signal bars at the right, IP, and `PING <n> ms` / `PING disconnected` / `PING unauthenticated` / `PING measuring`. While Wi-Fi is down this screen shows `Connecting to:`, the target SSID large, and animated dots instead of the RSSI, IP and ping rows |
| `DEVICE` | `UP <d> <hh:mm:ss>`, `RAM <free>/<total> KB`, `MIN FREE <n> KB`, `CPU <MHz>MHz <chip temp>C` |

Behaviour:

- Header shows the screen title and one dot per screen, filled for the current screen.
- Screens rotate every `SCREEN_DWELL_MS = 5000` ms, from boot and whether or not Wi-Fi is up: `SENSORS` and `DEVICE` only use local data, so the device keeps showing readings and uptime while it is offline.
- There is no separate Wi-Fi screen. The connecting state is the `NETWORK` screen itself, with its header and page dots kept, so it stays screen 2 of 3.
- The visible screen redraws every `DISPLAY_UPDATE_MS = 1000` ms; while the down-state `NETWORK` screen is on display it redraws every `CONNECTING_UPDATE_MS = 400` ms so the dots animate.
- Signal bars map RSSI to 0–4: `<= -100` → 0, `> -55` → 4, `> -67` → 3, `> -75` → 2, otherwise 1.
- The render path allocates nothing: rows are `char[20]` filled by `vsnprintf`, and the IP row formats octets directly instead of `IPAddress::toString()`, which would build a `String` on every redraw. Heap work is confined to WebSocket frames (`sendJson`, `onWsEvent`) and released when the handler returns, so a leak shows up as a declining `free_heap_kb` in `status` frames and on the DEVICE screen, and cycles of allocate/free chatter show up in `min_free_heap_kb`.
- `PING` is the round trip the server measured, echoed back in the next `ping` frame (`rtt_ms`).
- The value is aged out after `PING_STALE_MS = 60000` ms, so a stopped probe loop shows `PING measuring` instead of an old number.
- The bottom row states why there is no number: `PING disconnected` when the WebSocket is closed, `PING unauthenticated` while the auth handshake is pending.

## Commands handled

| `name` | Behaviour |
| --- | --- |
| `ping` | Replies `command_result` with `payload.pong = true`, plus `rtt_ms` when a measurement is known |
| `reboot` | Replies success, waits 100 ms, calls `ESP.restart()` |
| `set_telemetry_interval` | Reads `payload.sensors.interval_sec`, `payload.internal.interval_sec`, or a scalar `payload.interval_sec`; clamps to at least 5 s; echoes both values in the result. Without any interval it fails with `interval_sec required` |

Unknown names produce `command_result` with `ok = false` and `error = "unknown command"`.

## Logging

The firmware emits exactly one log frame, immediately after authenticating:

```json
{
  "type": "log",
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

There is no periodic log emission and no `command received` log; those exist only in the device simulator. The firmware version constant is `1.0.0-fw` and is reported in `status` frames.
