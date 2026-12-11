#include <Arduino.h>
#include <Wire.h>
#include <U8g2lib.h>

#include "ui.h"
#include "config.h"

// Display backend: blue SH1106 128x64 graphical OLED on I2C, drawn with
// the U8g2 library. The U8g2 object below is the library's driver type;
// everything else in this file is plain functions.

// U8g2 driver object, file-local
static U8G2_SH1106_128X64_NONAME_F_HW_I2C u8g2(U8G2_R0, U8X8_PIN_NONE);

// Content area below the header
static const int CONTENT_TOP = 13;
static const int CONTENT_H = 64 - CONTENT_TOP;

void displayInit() {
    Wire.begin(I2C_SDA, I2C_SCL);
    u8g2.begin();
}

// Header: plain title on the left, page dots on the right
static void drawHeader(const UiPage &page) {
    u8g2.setFont(u8g2_font_6x10_tr);
    u8g2.drawStr(0, 10, page.title);

    for (int i = 0; i < page.count; i++) {
        int cx = 126 - (page.count - 1 - i) * 9;  // right-aligned dots
        if (i == page.index)
            u8g2.drawDisc(cx, 6, 2);  // filled = current screen
        else
            u8g2.drawCircle(cx, 6, 2);
    }
}

static void drawSignalBars(int x, int y, int bars) {
    const int barWidth = 5, gap = 2;
    const int heights[4] = {5, 9, 13, 17};

    for (int i = 0; i < 4; i++) {
        int bx = x + i * (barWidth + gap);
        int bh = heights[i];
        int by = y + 20 - bh;
        if (i < bars)
            u8g2.drawBox(bx, by, barWidth, bh);    // filled = active bar
        else
            u8g2.drawFrame(bx, by, barWidth, bh);  // outline = inactive bar
    }
}

// ---- Hand-tuned layouts (the original look) ----

static void drawSensorsLayout(const UiPage &page) {
    // Big temperature, humidity and pressure underneath
    u8g2.setFont(u8g2_font_ncenB18_te);
    u8g2.drawUTF8(0, 36, page.rows[0].text);

    u8g2.setFont(u8g2_font_6x10_tr);
    u8g2.drawStr(0, 50, page.rows[1].text);
    u8g2.drawStr(0, 63, page.rows[2].text);
}

static void drawNetworkLayout(const UiPage &page) {
    // Network name
    u8g2.setFont(u8g2_font_6x10_tr);
    u8g2.drawStr(0, 23, page.rows[0].text);

    // Signal strength, big, with bars at the right
    u8g2.setFont(u8g2_font_ncenB14_tr);
    u8g2.drawStr(0, 44, page.rows[1].text);
    if (page.signalBars >= 0)
        drawSignalBars(100, 28, page.signalBars);

    // Address info and cloud latency
    u8g2.setFont(u8g2_font_5x7_tr);
    u8g2.drawStr(0, 54, page.rows[2].text);
    u8g2.drawStr(0, 63, page.rows[3].text);
}

// Wi-Fi down: the NETWORK page carries the connecting state, using the
// same baselines as the live layout so the page does not jump around.
static void drawNetworkDownLayout(const UiPage &page) {
    u8g2.setFont(u8g2_font_6x10_tr);
    u8g2.drawStr(0, 23, page.rows[0].text);  // "Connecting to:"

    u8g2.setFont(u8g2_font_ncenB14_tr);
    u8g2.drawStr(0, 44, page.rows[1].text);  // the SSID being joined

    u8g2.setFont(u8g2_font_6x10_tr);
    u8g2.drawStr(0, 60, page.rows[2].text);  // animated dots
}

static void drawDeviceLayout(const UiPage &page) {
    u8g2.setFont(u8g2_font_6x10_tr);
    u8g2.drawStr(0, 24, page.rows[0].text);
    u8g2.drawStr(0, 37, page.rows[1].text);
    u8g2.drawStr(0, 50, page.rows[2].text);
    u8g2.drawStr(0, 63, page.rows[3].text);
}

// ---- Generic fallback for pages without a tuned layout ----

static void drawAutoLayout(const UiPage &page) {
    // Layout: small rows 12 px apart (9 when tight), emphasis row 22 px.
    bool hasEmphasis = false;
    for (int i = 0; i < page.rowCount; i++)
        if (page.rows[i].emphasis) hasEmphasis = true;

    bool tight = false;
    int height = page.rowCount * 12 + (hasEmphasis ? 22 - 12 : 0);
    if (height > CONTENT_H) {
        tight = true;
        height = page.rowCount * 9 + (hasEmphasis ? 22 - 9 : 0);
    }

    int y = CONTENT_TOP + (CONTENT_H - height) / 2;
    int emphasisTop = -1;

    for (int i = 0; i < page.rowCount && i < UI_MAX_ROWS; i++) {
        const UiRow &row = page.rows[i];
        if (row.emphasis) {
            u8g2.setFont(u8g2_font_ncenB18_te);
            u8g2.drawUTF8(0, y + 18, row.text);
            emphasisTop = y;
            y += 22;
        } else if (tight) {
            u8g2.setFont(u8g2_font_5x7_tr);
            u8g2.drawStr(0, y + 6, row.text);
            y += 9;
        } else {
            u8g2.setFont(u8g2_font_6x10_tr);
            u8g2.drawStr(0, y + 8, row.text);
            y += 12;
        }
    }

    // Signal bars sit at the right edge of the emphasized row
    if (page.signalBars >= 0 && emphasisTop >= 0)
        drawSignalBars(100, emphasisTop + 1, page.signalBars);
}

void displayShow(const UiPage &page) {
    u8g2.clearBuffer();
    drawHeader(page);

    switch (page.layout) {
        case UI_LAYOUT_SENSORS:
            drawSensorsLayout(page);
            break;
        case UI_LAYOUT_NETWORK:
            drawNetworkLayout(page);
            break;
        case UI_LAYOUT_NETWORK_DOWN:
            drawNetworkDownLayout(page);
            break;
        case UI_LAYOUT_DEVICE:
            drawDeviceLayout(page);
            break;
        default:
            drawAutoLayout(page);
            break;
    }

    u8g2.sendBuffer();
}
