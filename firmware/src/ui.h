#pragma once

#define UI_MAX_ROWS 4

// Layout hint: a backend may hand-tune how a known page type is
// arranged; UI_LAYOUT_DEFAULT is auto-arranged.
enum UiLayout {
    UI_LAYOUT_DEFAULT,
    UI_LAYOUT_SENSORS,
    UI_LAYOUT_NETWORK,
    UI_LAYOUT_DEVICE,
};

// Portable screen description. Backends decide how to present it: the
// graphical OLED draws it with fonts, bars and an inverse header; a
// character LCD maps rows to its lines. New display = new backend.
struct UiRow {
    char text[20];
    bool emphasis = false;  // render prominently where the backend supports it
};

struct UiPage {
    const char *title = "";
    UiLayout layout = UI_LAYOUT_DEFAULT;
    int signalBars = -1;  // -1 = none, else 0-4
    int index = 0;         // position in the rotation, for page indicators
    int count = 1;
    UiRow rows[UI_MAX_ROWS];
    int rowCount = 0;
};

// One backend per display model, selected by DISPLAY_MODEL in config.h.
class DisplayBackend {
  public:
    virtual ~DisplayBackend() {}
    virtual void init() = 0;
    virtual void show(const UiPage &page) = 0;  // render + present
    virtual void showConnecting(const char *ssid, int dots) = 0;
};

// The backend selected by DISPLAY_MODEL in config.h
DisplayBackend &display();

// Map RSSI (dBm) to 0-4 signal bars
inline int uiRssiToBars(long rssi) {
    if (rssi <= -100) return 0;
    if (rssi > -55) return 4;  // excellent
    if (rssi > -67) return 3;  // good
    if (rssi > -75) return 2;  // fair
    return 1;                  // weak
}
