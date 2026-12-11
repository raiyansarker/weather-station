#include <Arduino.h>
#include <stdarg.h>

#include "screens.h"
#include "uplink.h"
#include "config.h"
#include "config_generated.h"
#include "ui.h"
#include "readings.h"

namespace {

// printf-style row filler; text is truncated to the row buffer
void setRow(UiRow &row, bool emphasis, const char *fmt, ...) {
    va_list args;
    va_start(args, fmt);
    vsnprintf(row.text, sizeof(row.text), fmt, args);
    va_end(args);
    row.emphasis = emphasis;
}

void buildSensors(UiPage &page) {
    page.title = "SENSORS";
    page.layout = UI_LAYOUT_SENSORS;
    page.signalBars = -1;
    setRow(page.rows[0], true, "%.1f °C", sensorsTemperatureC());
    setRow(page.rows[1], false, "HUM %.1f %%", sensorsHumidityPct());
    setRow(page.rows[2], false, "PRS %.1f hPa", sensorsPressureHpa());
    page.rowCount = 3;
}

void buildNetwork(UiPage &page) {
    page.title = "NETWORK";

    // Wi-Fi down: this screen carries the connecting state itself, so the
    // rotation keeps running and the other screens stay useful. The header
    // and page dots stay on, so it still reads as screen 2 of 3.
    if (!uplinkWifiUp()) {
        page.layout = UI_LAYOUT_NETWORK_DOWN;
        page.signalBars = -1;
        int dots = (int)((millis() / CONNECTING_UPDATE_MS) % 4);
        setRow(page.rows[0], false, "Connecting to:");
        setRow(page.rows[1], true, "%s", CONFIG_WIFI_SSID);
        setRow(page.rows[2], false, "%.*s", dots, "...");  // animated
        page.rowCount = 3;
        return;
    }

    page.layout = UI_LAYOUT_NETWORK;
    long rssi = uplinkRssi();
    page.signalBars = uiRssiToBars(rssi);

    setRow(page.rows[0], false, "%s", CONFIG_WIFI_SSID);
    setRow(page.rows[1], true, "%ld dBm", rssi);
    // Octets straight into the row buffer: IPAddress::toString() would build a
    // String on every redraw of this page, and the render path allocates
    // nothing on purpose.
    IPAddress ip = uplinkLocalIp();
    setRow(page.rows[2], false, "IP %u.%u.%u.%u", (unsigned)ip[0], (unsigned)ip[1],
           (unsigned)ip[2], (unsigned)ip[3]);

    // Bottom row: the round trip, or why there is none.
    long ping = uplinkPingMs();
    if (!uplinkCloudConnected())
        setRow(page.rows[3], false, "PING disconnected");
    else if (!uplinkCloudAuthed())
        setRow(page.rows[3], false, "PING unauthenticated");
    else if (ping >= 0)
        setRow(page.rows[3], false, "PING %ld ms", ping);
    else
        setRow(page.rows[3], false, "PING measuring");
    page.rowCount = 4;
}

void buildDevice(UiPage &page) {
    page.title = "DEVICE";
    page.layout = UI_LAYOUT_DEVICE;
    page.signalBars = -1;
    unsigned long up = readingsUptimeSec();
    setRow(page.rows[0], false, "UP %lud %02lu:%02lu:%02lu",
           up / 86400, (up % 86400) / 3600, (up % 3600) / 60, up % 60);
    setRow(page.rows[1], false, "RAM %u/%u KB",
           readingsFreeHeapKb(), readingsHeapSizeKb());
    setRow(page.rows[2], false, "MIN FREE %u KB", readingsMinFreeHeapKb());
    setRow(page.rows[3], false, "CPU %uMHz %dC", readingsCpuMhz(), readingsChipTempC());
    page.rowCount = 4;
}

struct Screen {
    const char *title;
    void (*build)(UiPage &);
};

// Adding a screen = one entry here.
const Screen SCREENS[] = {
    {"SENSORS", buildSensors},
    {"NETWORK", buildNetwork},
    {"DEVICE",  buildDevice},
};

const int SCREEN_COUNT = sizeof(SCREENS) / sizeof(SCREENS[0]);

int currentScreen = 0;
unsigned long lastSwitch = 0;
bool pageAnimating = false;  // set per drawn page, drives the redraw cadence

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
    UiPage page = {0};  // zeroed, C style; the builder sets every field
    const Screen &s = SCREENS[currentScreen];
    s.build(page);
    page.index = currentScreen;
    page.count = SCREEN_COUNT;
    pageAnimating = page.layout == UI_LAYOUT_NETWORK_DOWN;
    displayShow(page);
}

bool screensNeedsFastRefresh() {
    return pageAnimating;
}
