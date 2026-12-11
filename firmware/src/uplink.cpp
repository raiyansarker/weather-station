#include <Arduino.h>
#include <ArduinoJson.h>
#include <WebSocketsClient.h>
#include <WiFi.h>
#include <mbedtls/base64.h>

#include <math.h>
#include <stdlib.h>

#include "uplink.h"
#include "readings.h"
extern "C" {
#include "tweetnacl.h"
}

#define FIRMWARE_VERSION "1.0.0-fw"

extern "C" int crypto_sign_seed_keypair(unsigned char *pk, unsigned char *sk, const unsigned char *seed);

extern "C" void randombytes(unsigned char *out, unsigned long long n) {
    while (n >= 4) {
        uint32_t r = esp_random();
        out[0] = r; out[1] = r >> 8; out[2] = r >> 16; out[3] = r >> 24;
        out += 4; n -= 4;
    }
    if (n) {
        uint32_t r = esp_random();
        while (n--) *out++ = r & 0xff, r >>= 8;
    }
}

namespace {

static char storedSsid[33];
static char storedPass[64];
static unsigned long lastAttempt = 0;

static void wifiConnect(const char *ssid, const char *password) {
    snprintf(storedSsid, sizeof(storedSsid), "%s", ssid);
    snprintf(storedPass, sizeof(storedPass), "%s", password);
    WiFi.mode(WIFI_STA);
    bool started = WiFi.begin(ssid, password);
    lastAttempt = millis();
    Serial.printf("wifi: begin(%s) started=%d\n", ssid, started);
}

static void wifiEnsureConnected() {
    if (WiFi.status() == WL_CONNECTED) return;
    if (WiFi.status() != WL_IDLE_STATUS && WiFi.status() != WL_DISCONNECTED) return;
    if (millis() - lastAttempt < 15000) return;
    lastAttempt = millis();
    Serial.println("wifi: retrying begin");
    WiFi.disconnect(false);
    WiFi.begin(storedSsid, storedPass);
}

DeviceConfig cfgStore;
const DeviceConfig *cfg = &cfgStore;
WebSocketsClient ws;

uint8_t publicKey[32];
uint8_t privateKey[64];

bool wifiUp = false;
bool socketUp = false;
bool authenticated = false;
long lastPingMs = -1;
unsigned long lastPingAtMs = 0;

// A probe runs every 15 s; anything older than this is no longer a
// measurement of the current link.
const unsigned long PING_STALE_MS = 60000;

unsigned long lastTelemetryMs = 0;
unsigned long lastStatusMs = 0;
bool warnedNoSensors = false;  // one Serial line per state change
unsigned long sensorsEveryMs = 60000;
unsigned long internalEveryMs = 60000;

const char *fwVersion() { return FIRMWARE_VERSION; }

void sendJson(JsonDocument &doc) {
    String out;
    serializeJson(doc, out);
    ws.sendTXT(out);
}

void sendLog(const char *level, const char *source, const char *message, JsonObject fields) {
    JsonDocument doc;
    doc["type"] = "log";
    doc["level"] = level;
    doc["source"] = source;
    doc["message"] = message;
    if (!fields.isNull()) doc["fields"] = fields;
    sendJson(doc);
}

void sendTelemetry() {
    if (!cfg->sensorsEnabled) return;

    // No real readings, no frame: the API stores missing fields as 0, so a
    // synthetic value would be saved as if it had been measured.
    if (!readingsAllReal()) {
        if (!warnedNoSensors) {
            warnedNoSensors = true;
            Serial.printf("telemetry: held back, no real sensor readings yet\n");
        }
        return;
    }
    if (warnedNoSensors) {
        warnedNoSensors = false;
        Serial.printf("telemetry: sending, sensors are live\n");
    }

    // Straight from the AHT20 / BMP280 cache in readings.cpp.
    JsonDocument doc;
    doc["type"] = "telemetry";
    doc["temperature_c"] = roundf(sensorsTemperatureC() * 10) / 10.0;
    doc["relative_humidity_pct"] = roundf(sensorsHumidityPct() * 10) / 10.0;
    doc["pressure_hpa"] = roundf(sensorsPressureHpa() * 10) / 10.0;
    doc["light_level"] = 0;  // no light sensor is fitted on the board
    sendJson(doc);
}

void sendStatus() {
    if (!cfg->internalEnabled) return;
    long rssi = WiFi.RSSI();
    unsigned heapKb = ESP.getFreeHeap() / 1024;
    unsigned long up = millis() / 1000;

    JsonDocument doc;
    doc["type"] = "status";
    doc["wifi_rssi_dbm"] = (int)rssi;
    doc["free_heap_kb"] = (int)heapKb;
    doc["uptime_sec"] = (int)up;
    doc["firmware"] = fwVersion();
    doc["ip"] = WiFi.localIP().toString();
    doc["ssid"] = cfg->ssid;
    sendJson(doc);
}

void sendCommandResult(const char *id, bool ok, const char *error, JsonDocument payload) {
    JsonDocument doc;
    doc["type"] = "command_result";
    doc["id"] = id;
    doc["ok"] = ok;
    if (error && error[0]) doc["error"] = error;
    if (!payload.isNull()) doc["payload"] = payload;
    sendJson(doc);
}

void handleCommand(const char *id, const char *name, JsonObject payload) {
    JsonDocument resultPayload;

    if (strcmp(name, "ping") == 0) {
        resultPayload["pong"] = true;
        long rtt = uplinkPingMs();  // -1 once the sample is stale
        if (rtt > 0) resultPayload["rtt_ms"] = rtt;
        sendCommandResult(id, true, "", resultPayload);
    } else if (strcmp(name, "reboot") == 0) {
        sendCommandResult(id, true, "", resultPayload);
        delay(100);
        ESP.restart();
    } else if (strcmp(name, "set_telemetry_interval") == 0) {
        bool changed = false;
        unsigned sensorsNew = sensorsEveryMs / 1000;
        unsigned internalNew = internalEveryMs / 1000;
        if (!payload.isNull()) {
            JsonObject sensorsObj = payload["sensors"].as<JsonObject>();
            if (!sensorsObj.isNull() && (unsigned)payload["sensors"]["interval_sec"] > 0) {
                sensorsNew = payload["sensors"]["interval_sec"];
                changed = true;
            }
            JsonObject internalObj = payload["internal"].as<JsonObject>();
            if (!internalObj.isNull() && (unsigned)payload["internal"]["interval_sec"] > 0) {
                internalNew = payload["internal"]["interval_sec"];
                changed = true;
            }
            if (!changed && (unsigned)payload["interval_sec"] > 0) {
                sensorsNew = payload["interval_sec"];
                internalNew = payload["interval_sec"];
                changed = true;
            }
        }
        if (!changed) {
            sendCommandResult(id, false, "interval_sec required", resultPayload);
            return;
        }
        if (sensorsNew < 5) sensorsNew = 5;
        if (internalNew < 5) internalNew = 5;
        sensorsEveryMs = sensorsNew * 1000UL;
        internalEveryMs = internalNew * 1000UL;
        resultPayload["sensors_interval_sec"] = (int)sensorsNew;
        resultPayload["internal_interval_sec"] = (int)internalNew;
        sendCommandResult(id, true, "", resultPayload);
    } else {
        sendCommandResult(id, false, "unknown command", resultPayload);
    }
}

void sendAuth(const char *nonce) {
    // crypto_sign writes n + 64 bytes into its output buffer, and the nonce
    // arrives from the network with no length check of its own, so the message
    // is built into a bounded buffer and refused if it does not fit. A longer
    // nonce must not be able to write past the stack: 3 + "<device_id>" (47
    // max) + 1 + "<nonce>" stays at 94 bytes for the API's 43-char nonce.
    char msg[128];
    int msgLen = snprintf(msg, sizeof(msg), "v1|%s|%s", cfg->deviceId, nonce);
    if (msgLen < 0 || (size_t)msgLen >= sizeof(msg)) {
        Serial.printf("auth: canonical message of %d bytes does not fit, not authenticating\n",
                      msgLen);
        return;
    }

    uint8_t signedMsg[sizeof(msg) + 64];  // covers the longest message that fits
    unsigned long long signedLen = 0;
    crypto_sign(signedMsg, &signedLen, (const unsigned char *)msg, msgLen, privateKey);

    unsigned char sigB64[128];
    size_t sigB64Len = 0;
    mbedtls_base64_encode(sigB64, sizeof(sigB64), &sigB64Len, signedMsg, 64);

    JsonDocument doc;
    doc["type"] = "auth";
    doc["device_id"] = cfg->deviceId;
    doc["signature"] = (const char *)sigB64;
    sendJson(doc);
    authenticated = true;

    JsonDocument fields;
    fields["device_id"] = cfg->deviceId;
    fields["name"] = cfg->name;
    fields["location"] = cfg->location;
    fields["firmware"] = fwVersion();
    sendLog("info", "auth", "device online", fields.as<JsonObject>());
}

void onWsEvent(WStype_t type, uint8_t *payload, size_t length) {
    switch (type) {
        case WStype_CONNECTED:
            socketUp = true;
            authenticated = false;
            lastPingMs = -1;
            break;
        case WStype_DISCONNECTED:
            socketUp = false;
            authenticated = false;
            lastPingMs = -1;
            break;
        case WStype_TEXT: {
            JsonDocument doc;
            DeserializationError err = deserializeJson(doc, payload, length);
            if (err) return;
            const char *msgType = doc["type"] | "";

            if (strcmp(msgType, "challenge") == 0) {
                const char *nonce = doc["nonce"] | "";
                if (nonce[0]) sendAuth(nonce);
            } else if (strcmp(msgType, "ping") == 0) {
                // rtt_ms is the previous server-measured round trip.
                long rtt = (long)(doc["rtt_ms"] | 0L);
                if (rtt > 0 && rtt < 100000) {
                    lastPingMs = rtt;
                    lastPingAtMs = millis();
                }
                // Echo ts back untouched: a millisecond timestamp does not
                // fit in a 32-bit long, so it must stay 64-bit.
                JsonDocument pong;
                pong["type"] = "pong";
                if (!(doc["id"].isNull())) pong["id"] = doc["id"];
                pong["ts"] = doc["ts"] | (int64_t)0;
                sendJson(pong);
            } else if (strcmp(msgType, "command") == 0) {
                handleCommand(doc["id"] | "", doc["name"] | "", doc["payload"].as<JsonObject>());
            } else if (strcmp(msgType, "error") == 0) {
                Serial.printf("ws error: %s\n", (const char *)(doc["message"] | ""));
            }
            break;
        }
        default:
            break;
    }
}

}  // namespace

void uplinkBegin(const DeviceConfig &config) {
    cfgStore = config;
    wifiConnect(config.ssid, config.password);
    crypto_sign_seed_keypair(publicKey, privateKey, cfg->seed);
    sensorsEveryMs = cfg->sensorsIntervalSec * 1000UL;
    internalEveryMs = cfg->internalIntervalSec * 1000UL;

    if (cfg->wsTls) {
        ws.beginSSL(cfg->wsHost, cfg->wsPort, cfg->wsPath);
    } else {
        ws.begin(cfg->wsHost, cfg->wsPort, cfg->wsPath);
    }
    ws.onEvent(onWsEvent);
    ws.setReconnectInterval(3000);
}

void uplinkLoop() {
    wifiEnsureConnected();
    bool up = WiFi.status() == WL_CONNECTED;
    if (up && !wifiUp) {
        wifiUp = true;
        lastTelemetryMs = 0;
        lastStatusMs = 0;
    } else if (!up && wifiUp) {
        wifiUp = false;
        socketUp = false;
        authenticated = false;
        lastPingMs = -1;
    }
    if (!up) return;

    ws.loop();

    unsigned long now = millis();
    if (authenticated) {
        if (sensorsEveryMs > 0 && now - lastTelemetryMs >= sensorsEveryMs) {
            lastTelemetryMs = now;
            sendTelemetry();
        }
        if (internalEveryMs > 0 && now - lastStatusMs >= internalEveryMs) {
            lastStatusMs = now;
            sendStatus();
        }
    }
}

bool uplinkWifiUp() { return wifiUp; }
long uplinkRssi() { return WiFi.RSSI(); }
IPAddress uplinkLocalIp() { return WiFi.localIP(); }
bool uplinkCloudConnected() { return socketUp; }
bool uplinkCloudAuthed() { return authenticated; }
bool uplinkSensorsEnabled() { return cfg->sensorsEnabled; }

long uplinkPingMs() {
    if (lastPingMs < 0) return -1;
    if (millis() - lastPingAtMs > PING_STALE_MS) return -1;
    return lastPingMs;
}
