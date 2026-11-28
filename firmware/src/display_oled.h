#pragma once

#include "ui.h"
#include <U8g2lib.h>

// Blue SH1106 128x64 graphical OLED, U8g2 driver.
class OledDisplay : public DisplayBackend {
  public:
    OledDisplay();

    void init() override;
    void show(const UiPage &page) override;
    void showConnecting(const char *ssid, int dots) override;

  private:
    void drawHeader(const UiPage &page);
    void drawSignalBars(int x, int y, int bars);
    void drawSensorsLayout(const UiPage &page);
    void drawNetworkLayout(const UiPage &page);
    void drawDeviceLayout(const UiPage &page);
    void drawAutoLayout(const UiPage &page);

    U8G2_SH1106_128X64_NONAME_F_HW_I2C _u8g2;
};
