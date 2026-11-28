#include <Arduino.h>
#include <Wire.h>

#include "display_oled.h"
#include "config.h"

// Content area below the header bar
static const int CONTENT_TOP = 13;
static const int CONTENT_H = 64 - CONTENT_TOP;

OledDisplay::OledDisplay() : _u8g2(U8G2_R0, U8X8_PIN_NONE) {}

void OledDisplay::init() {
    Wire.begin(I2C_SDA, I2C_SCL);
    _u8g2.begin();
}

void OledDisplay::drawHeader(const UiPage &page) {
    // Solid bar with inverted ink: on a monochrome panel this is the
    // equivalent of a colored title strip.
    _u8g2.setDrawColor(1);
    _u8g2.drawBox(0, 0, 128, 12);

    _u8g2.setDrawColor(0);  // inverted ink inside the bar
    _u8g2.setFont(u8g2_font_6x10_tr);
    _u8g2.drawStr(2, 9, page.title);

    for (int i = 0; i < page.count; i++) {
        int cx = 126 - (page.count - 1 - i) * 9;  // right-aligned dots
        if (i == page.index)
            _u8g2.drawDisc(cx, 6, 2);
        else
            _u8g2.drawCircle(cx, 6, 2);
    }

    _u8g2.setDrawColor(1);  // back to normal ink
}

void OledDisplay::drawSignalBars(int x, int y, int bars) {
    const int barWidth = 5, gap = 2;
    const int heights[4] = {5, 9, 13, 17};

    for (int i = 0; i < 4; i++) {
        int bx = x + i * (barWidth + gap);
        int bh = heights[i];
        int by = y + 20 - bh;
        if (i < bars)
            _u8g2.drawBox(bx, by, barWidth, bh);    // filled = active bar
        else
            _u8g2.drawFrame(bx, by, barWidth, bh);  // outline = inactive bar
    }
}

void OledDisplay::show(const UiPage &page) {
    _u8g2.clearBuffer();
    drawHeader(page);

    switch (page.layout) {
        case UI_LAYOUT_SENSORS:
            drawSensorsLayout(page);
            break;
        case UI_LAYOUT_NETWORK:
            drawNetworkLayout(page);
            break;
        case UI_LAYOUT_DEVICE:
            drawDeviceLayout(page);
            break;
        default:
            drawAutoLayout(page);
            break;
    }

    _u8g2.sendBuffer();
}

// ---- Hand-tuned layouts (the original look) ----

void OledDisplay::drawSensorsLayout(const UiPage &page) {
    // Big temperature, humidity and pressure underneath
    _u8g2.setFont(u8g2_font_ncenB18_te);
    _u8g2.drawUTF8(0, 36, page.rows[0].text);

    _u8g2.setFont(u8g2_font_6x10_tr);
    _u8g2.drawStr(0, 50, page.rows[1].text);
    _u8g2.drawStr(0, 63, page.rows[2].text);
}

void OledDisplay::drawNetworkLayout(const UiPage &page) {
    // Network name
    _u8g2.setFont(u8g2_font_6x10_tr);
    _u8g2.drawStr(0, 23, page.rows[0].text);

    // Signal strength, big, with bars at the right
    _u8g2.setFont(u8g2_font_ncenB14_tr);
    _u8g2.drawStr(0, 44, page.rows[1].text);
    if (page.signalBars >= 0)
        drawSignalBars(100, 28, page.signalBars);

    // Address info and cloud latency
    _u8g2.setFont(u8g2_font_5x7_tr);
    _u8g2.drawStr(0, 54, page.rows[2].text);
    _u8g2.drawStr(0, 63, page.rows[3].text);
}

void OledDisplay::drawDeviceLayout(const UiPage &page) {
    _u8g2.setFont(u8g2_font_6x10_tr);
    _u8g2.drawStr(0, 24, page.rows[0].text);
    _u8g2.drawStr(0, 37, page.rows[1].text);
    _u8g2.drawStr(0, 50, page.rows[2].text);
    _u8g2.drawStr(0, 63, page.rows[3].text);
}

// ---- Generic fallback for pages without a tuned layout ----

void OledDisplay::drawAutoLayout(const UiPage &page) {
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
            _u8g2.setFont(u8g2_font_ncenB18_te);
            _u8g2.drawUTF8(0, y + 18, row.text);
            emphasisTop = y;
            y += 22;
        } else if (tight) {
            _u8g2.setFont(u8g2_font_5x7_tr);
            _u8g2.drawStr(0, y + 6, row.text);
            y += 9;
        } else {
            _u8g2.setFont(u8g2_font_6x10_tr);
            _u8g2.drawStr(0, y + 8, row.text);
            y += 12;
        }
    }

    // Signal bars sit at the right edge of the emphasized row
    if (page.signalBars >= 0 && emphasisTop >= 0)
        drawSignalBars(100, emphasisTop + 1, page.signalBars);
}

void OledDisplay::showConnecting(const char *ssid, int dots) {
    _u8g2.clearBuffer();

    _u8g2.setFont(u8g2_font_6x10_tr);
    _u8g2.drawStr(0, 10, "Connecting to:");

    _u8g2.setFont(u8g2_font_ncenB14_tr);
    _u8g2.drawStr(0, 32, ssid);

    _u8g2.setFont(u8g2_font_6x10_tr);
    char buf[8] = {0};
    for (int i = 0; i < dots && i < 3; i++) buf[i] = '.';
    _u8g2.drawStr(0, 55, buf);

    _u8g2.sendBuffer();
}
