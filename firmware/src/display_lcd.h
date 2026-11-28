#pragma once

#include "ui.h"

// 16x4 HD44780 character LCD over I2C (PCF8574 backpack).
class LcdDisplay : public DisplayBackend {
  public:
    void init() override;
    void show(const UiPage &page) override;
    void showConnecting(const char *ssid, int dots) override;

  private:
    void printLine(int row, const char *text);  // 16 cols, ASCII only, padded
};
