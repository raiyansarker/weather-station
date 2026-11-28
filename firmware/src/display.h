#pragma once

#include <U8g2lib.h>

// The one place that knows about the display hardware:
// blue SH1106 128x64 OLED on I2C (SDA 22 / SCL 21).
extern U8G2_SH1106_128X64_NONAME_F_HW_I2C display;

void displaySetup();

// Title bar: screen name on the left, right-aligned page dots
void drawHeader(const char *title, int page, int pageCount);

// Map RSSI (dBm) to 0-4 signal bars
int rssiToBars(long rssi);

// Draw 0-4 signal-strength bars, bottom-aligned, in a 26x20 box at (x, y)
void drawSignalBars(int x, int y, int bars);
