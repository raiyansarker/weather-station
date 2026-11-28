#include <Arduino.h>

#include "config.h"
#include "ui.h"
#include "wifi_link.h"
#include "screens.h"
#include "sensors.h"

unsigned long lastUpdate = 0;
bool wasConnected = false;

void setup() {
    Serial.begin(115200);

    display().init();

    // Connect to Wi-Fi (station mode); auto-reconnect if the link drops.
    // This also starts the background cloud-ping task.
    wifiConnect();

    // Show the connecting screen right away
    screensDrawConnecting();
}

void loop() {
    // Connected: the normal 5 s cadence. Connecting: redraw fast so the
    // dots animate and the screen never looks frozen.
    unsigned long interval =
        wifiConnected() ? DISPLAY_UPDATE_MS : CONNECTING_UPDATE_MS;
    if (millis() - lastUpdate < interval) return;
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

        sensorsUpdate();
        screensDraw();

        Serial.print("RSSI: ");
        Serial.print(wifiRssi());
        Serial.println(" dBm");
    }
}
