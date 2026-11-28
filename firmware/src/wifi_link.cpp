#include <Arduino.h>
#include <WiFi.h>

#include "wifi_link.h"
#include "config.h"

void wifiConnect() {
    WiFi.mode(WIFI_STA);
    WiFi.setAutoReconnect(true);
    WiFi.begin(WIFI_SSID, WIFI_PASSWORD);

    Serial.print("Connecting to Wi-Fi: ");
    Serial.println(WIFI_SSID);
}

bool wifiConnected() { return WiFi.status() == WL_CONNECTED; }
long wifiRssi() { return WiFi.RSSI(); }
IPAddress wifiLocalIp() { return WiFi.localIP(); }

// ---- Cloud ping ----
// Measures the round-trip to the API server (DNS + TCP handshake; TLS is
// skipped since only latency matters). The WebSocket heartbeat will
// replace this once the device talks to the cloud for real.
static long pingMs = -1;

void wifiProbePing() {
    WiFiClient client;
    unsigned long t0 = micros();
    bool ok = client.connect(CLOUD_HOST, CLOUD_PORT, 1500);  // 1.5 s timeout
    unsigned long rttUs = micros() - t0;
    client.stop();

    pingMs = ok ? (long)(rttUs / 1000UL) : -1;

    if (ok)
        Serial.printf("Cloud ping: %ld ms\n", pingMs);
    else
        Serial.printf("Cloud ping: unreachable (%s:%u)\n", CLOUD_HOST, CLOUD_PORT);
}

long wifiPingMs() { return pingMs; }
