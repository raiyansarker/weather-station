#include <Arduino.h>

#include "config.h"
#include "display.h"
#include "wifi_link.h"
#include "screens.h"
#include "sensors.h"

unsigned long lastUpdate = 0;
unsigned long lastPing = 0;
bool wasConnected = false;

void setup() {
    Serial.begin(115200);

    displaySetup();

    // Connect to Wi-Fi (station mode); auto-reconnect if the link drops
    wifiConnect();

    // Show the connecting screen right away
    screensDrawConnecting();
    display.sendBuffer();
}

void loop() {
    if (millis() - lastUpdate < DISPLAY_UPDATE_MS) return;
    lastUpdate = millis();

    if (!wifiConnected()) {
        screensDrawConnecting();

        if (wasConnected) {
            Serial.println("Wi-Fi connection lost, reconnecting...");
            wasConnected = false;
        }
    } else {
        if (!wasConnected) {
            Serial.print("Connected! IP: ");
            Serial.println(wifiLocalIp());
            wasConnected = true;
            screensReset();  // start on the first screen
        }

        // Rotate to the next screen when the dwell time is up
        screensAdvanceIfDue();

        // Probe the cloud endpoint on its own schedule (blocks up to 1.5 s)
        if (millis() - lastPing >= PING_INTERVAL_MS) {
            lastPing = millis();
            wifiProbePing();
        }

        sensorsUpdate();
        screensDraw();

        Serial.print("RSSI: ");
        Serial.print(wifiRssi());
        Serial.println(" dBm");
    }

    display.sendBuffer();
}
