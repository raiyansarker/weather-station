#include <Arduino.h>
#include <WiFi.h>
#include <freertos/FreeRTOS.h>
#include <freertos/task.h>

#include "wifi_link.h"
#include "config.h"

static void pingTask(void *);

void wifiConnect() {
    WiFi.mode(WIFI_STA);
    WiFi.setAutoReconnect(true);
    WiFi.begin(WIFI_SSID, WIFI_PASSWORD);

    Serial.print("Connecting to Wi-Fi: ");
    Serial.println(WIFI_SSID);

    // The ping probe lives on its own task: DNS + TCP can block for
    // seconds when the cloud is slow or unreachable, and that must
    // never stall the display loop.
    xTaskCreate(pingTask, "cloud-ping", 4096, nullptr, 1, nullptr);
}

bool wifiConnected() { return WiFi.status() == WL_CONNECTED; }
long wifiRssi() { return WiFi.RSSI(); }
IPAddress wifiLocalIp() { return WiFi.localIP(); }

// ---- Cloud ping ----
// Measures the round-trip to the API server (DNS + TCP handshake; TLS is
// skipped since only latency matters). The WebSocket heartbeat will
// replace this once the device talks to the cloud for real.
//
// Plain volatile is enough on this target: an aligned 32-bit store cannot
// tear, and the reader only ever wants the newest value. Classic C.
static volatile long pingMs = -1;

static void pingTask(void *) {
    for (;;) {
        long result = -1;
        if (WiFi.status() == WL_CONNECTED) {
            WiFiClient client;
            unsigned long t0 = micros();
            bool ok = client.connect(CLOUD_HOST, CLOUD_PORT, 1500);  // 1.5 s timeout
            unsigned long rttUs = micros() - t0;
            client.stop();
            result = ok ? (long)(rttUs / 1000UL) : -1;

            if (ok)
                Serial.printf("Cloud ping: %ld ms\n", result);
            else
                Serial.printf("Cloud ping: unreachable (%s:%u)\n",
                               CLOUD_HOST, (unsigned)CLOUD_PORT);
        }
        pingMs = result;
        vTaskDelay(pdMS_TO_TICKS(PING_INTERVAL_MS));
    }
}

long wifiPingMs() { return pingMs; }
