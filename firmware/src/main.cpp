#include <Arduino.h>

#include "config.h"
#include "display.h"
#include "wifi_link.h"
#include "sensors.h"
#include "telemetry.h"

// ---- Screens ----
enum ScreenId {
    SCREEN_SENSORS = 0,
    SCREEN_NETWORK = 1,
    SCREEN_DEVICE  = 2,
    SCREEN_COUNT    = 3
};

int currentScreen = SCREEN_SENSORS;
unsigned long lastSwitch = 0;

unsigned long lastUpdate = 0;
bool wasConnected = false;

// ---- Cloud ping scheduling ----
unsigned long lastPing = 0;

void drawConnectingScreen() {
    display.clearBuffer();

    display.setFont(u8g2_font_6x10_tr);
    display.drawStr(0, 10, "Connecting to:");

    display.setFont(u8g2_font_ncenB14_tr);
    display.drawStr(0, 32, WIFI_SSID);

    // Animated dots so you can see it is alive
    display.setFont(u8g2_font_6x10_tr);
    int dots = (millis() / 400) % 4;
    char buf[8] = {0};
    for (int i = 0; i < dots; i++) buf[i] = '.';
    display.drawStr(0, 55, buf);
}

// Draw the current screen (filled in one feature at a time)
void drawCurrentScreen() {
    display.clearBuffer();

    switch (currentScreen) {
        case SCREEN_SENSORS:
            drawHeader("SENSORS", currentScreen, SCREEN_COUNT);

            {
                char line[24];

                // Big temperature reading
                display.setFont(u8g2_font_ncenB18_te);
                snprintf(line, sizeof(line), "%.1f °C", sensorsTemperatureC());
                display.drawUTF8(0, 36, line);

                // Humidity (AHT20) and pressure (BMP280)
                display.setFont(u8g2_font_6x10_tr);
                snprintf(line, sizeof(line), "HUM %.1f %%", sensorsHumidityPct());
                display.drawStr(0, 50, line);
                snprintf(line, sizeof(line), "PRS %.1f hPa", sensorsPressureHpa());
                display.drawStr(0, 63, line);
            }
            break;
        case SCREEN_NETWORK: {
            drawHeader("NETWORK", currentScreen, SCREEN_COUNT);

            char line[20];

            // Network name
            display.setFont(u8g2_font_6x10_tr);
            display.drawStr(0, 23, WIFI_SSID);

            // Signal strength, big, with bars at the right
            long rssi = wifiRssi();
            snprintf(line, sizeof(line), "%ld dBm", rssi);
            display.setFont(u8g2_font_ncenB14_tr);
            display.drawStr(0, 44, line);
            drawSignalBars(100, 28, rssiToBars(rssi));

            // Address info and cloud latency
            display.setFont(u8g2_font_5x7_tr);
            snprintf(line, sizeof(line), "IP %s", wifiLocalIp().toString().c_str());
            display.drawStr(0, 54, line);
            long ping = wifiPingMs();
            if (ping >= 0)
                snprintf(line, sizeof(line), "PING %ld ms", ping);
            else
                snprintf(line, sizeof(line), "PING --");
            display.drawStr(0, 63, line);
            break;
        }
        case SCREEN_DEVICE: {
            drawHeader("DEVICE", currentScreen, SCREEN_COUNT);

            char line[24];

            display.setFont(u8g2_font_6x10_tr);

            // Uptime since boot
            unsigned long up = telemetryUptimeSec();
            snprintf(line, sizeof(line), "UP %lud %02lu:%02lu:%02lu",
                     up / 86400, (up % 86400) / 3600, (up % 3600) / 60, up % 60);
            display.drawStr(0, 24, line);

            // Heap usage: free out of total
            snprintf(line, sizeof(line), "RAM %u/%u KB",
                     telemetryFreeHeapKb(), telemetryHeapSizeKb());
            display.drawStr(0, 37, line);

            // Lowest free heap seen since boot
            snprintf(line, sizeof(line), "MIN FREE %u KB", telemetryMinFreeHeapKb());
            display.drawStr(0, 50, line);

            // CPU frequency and chip temperature
            snprintf(line, sizeof(line), "CPU %uMHz %dC",
                     telemetryCpuMhz(), telemetryChipTempC());
            display.drawStr(0, 63, line);
            break;
        }
    }
}

void setup() {
    Serial.begin(115200);

    displaySetup();

    // Connect to Wi-Fi (station mode); auto-reconnect if the link drops
    wifiConnect();

    // Show the connecting screen right away
    drawConnectingScreen();
    display.sendBuffer();
}

void loop() {
    if (millis() - lastUpdate < DISPLAY_UPDATE_MS) return;
    lastUpdate = millis();

    bool connected = wifiConnected();

    if (!connected) {
        drawConnectingScreen();

        if (wasConnected) {
            Serial.println("Wi-Fi connection lost, reconnecting...");
            wasConnected = false;
        }
    } else {
        if (!wasConnected) {
            Serial.print("Connected! IP: ");
            Serial.println(wifiLocalIp());
            wasConnected = true;
            lastSwitch = millis();  // start on the first screen
            currentScreen = SCREEN_SENSORS;
        }

        // Rotate to the next screen when the dwell time is up
        if (millis() - lastSwitch >= SCREEN_DWELL_MS) {
            lastSwitch = millis();
            currentScreen = (currentScreen + 1) % SCREEN_COUNT;
        }

        // Probe the cloud endpoint on its own schedule (blocks up to 1.5 s)
        if (millis() - lastPing >= PING_INTERVAL_MS) {
            lastPing = millis();
            wifiProbePing();
        }

        sensorsUpdate();
        drawCurrentScreen();

        Serial.print("RSSI: ");
        Serial.print(wifiRssi());
        Serial.println(" dBm");
    }

    display.sendBuffer();
}
