#pragma once

#include <stdint.h>

#define UI_MAX_ROWS 4

// Layout hint: a backend may hand-tune how a known page type is
// arranged; UI_LAYOUT_DEFAULT is auto-arranged.
enum UiLayout {
    UI_LAYOUT_DEFAULT,
    UI_LAYOUT_SENSORS,
    UI_LAYOUT_NETWORK,
    UI_LAYOUT_NETWORK_DOWN,  // NETWORK page while Wi-Fi is down (connecting)
    UI_LAYOUT_DEVICE,
};

// Portable screen description: what to show, not how. The display
// backend decides presentation; a new display = a new backend file.
// Plain data, C style: the builder sets every field.
struct UiRow {
    char text[20];
    bool emphasis;  // render prominently where supported
};

struct UiPage {
    const char *title;
    UiLayout layout;
    int signalBars;  // -1 = none, else 0-4
    int index;       // position in the rotation, for page indicators
    int count;
    UiRow rows[UI_MAX_ROWS];
    int rowCount;
};

// Display backend interface: one implementation per display model
// (currently display_oled.cpp). Swap displays by swapping the
// backend file that defines these.
void displayInit();
void displayShow(const UiPage &page);  // render + present

// Map RSSI (dBm) to 0-4 signal bars
inline int uiRssiToBars(long rssi) {
    if (rssi <= -100) return 0;
    if (rssi > -55) return 4;  // excellent
    if (rssi > -67) return 3;  // good
    if (rssi > -75) return 2;  // fair
    return 1;                  // weak
}
