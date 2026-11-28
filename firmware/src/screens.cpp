#include <Arduino.h>

#include "screens.h"
#include "config.h"
#include "display.h"
#include "wifi_link.h"
#include "sensors.h"
#include "telemetry.h"

namespace {

void drawSensors() {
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

void drawNetwork() {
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
}

void drawDevice() {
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
    snprintf(line, sizeof(line), "CPU %uMHz %dC", telemetryCpuMhz(), telemetryChipTempC());
    display.drawStr(0, 63, line);
}

struct Screen {
    const char *title;
    void (*draw)();
};

// Adding a screen = one entry here.
const Screen SCREENS[] = {
    {"SENSORS", drawSensors},
    {"NETWORK", drawNetwork},
    {"DEVICE",  drawDevice},
};

const int SCREEN_COUNT = sizeof(SCREENS) / sizeof(SCREENS[0]);

int currentScreen = 0;
unsigned long lastSwitch = 0;

}  // namespace

void screensReset() {
    currentScreen = 0;
    lastSwitch = millis();
}

void screensAdvanceIfDue() {
    if (millis() - lastSwitch < SCREEN_DWELL_MS) return;
    lastSwitch = millis();
    currentScreen = (currentScreen + 1) % SCREEN_COUNT;
}

void screensDraw() {
    display.clearBuffer();
    const Screen &s = SCREENS[currentScreen];
    drawHeader(s.title, currentScreen, SCREEN_COUNT);
    s.draw();
}

void screensDrawConnecting() {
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
