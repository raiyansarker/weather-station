#include "display.h"
#include <Wire.h>

U8G2_SH1106_128X64_NONAME_F_HW_I2C display(
    U8G2_R0,
    U8X8_PIN_NONE
);

void displaySetup() {
    Wire.begin(22, 21);
    display.begin();
}

void drawHeader(const char *title, int page, int pageCount) {
    // Solid bar with inverted ink: on a monochrome panel this is the
    // equivalent of a colored title strip.
    display.setDrawColor(1);
    display.drawBox(0, 0, 128, 12);

    display.setDrawColor(0);  // inverted ink inside the bar
    display.setFont(u8g2_font_6x10_tr);
    display.drawStr(2, 9, title);

    for (int i = 0; i < pageCount; i++) {
        int cx = 126 - (pageCount - 1 - i) * 9;  // right-aligned dots
        if (i == page)
            display.drawDisc(cx, 6, 2);
        else
            display.drawCircle(cx, 6, 2);
    }

    display.setDrawColor(1);  // back to normal ink
}

int rssiToBars(long rssi) {
    if (rssi <= -100) return 0;
    if (rssi > -55) return 4;  // excellent
    if (rssi > -67) return 3;  // good
    if (rssi > -75) return 2;  // fair
    return 1;                  // weak
}

void drawSignalBars(int x, int y, int bars) {
    const int barWidth = 5, gap = 2;
    const int heights[4] = {5, 9, 13, 17};

    for (int i = 0; i < 4; i++) {
        int bx = x + i * (barWidth + gap);
        int bh = heights[i];
        int by = y + 20 - bh;
        if (i < bars)
            display.drawBox(bx, by, barWidth, bh);    // filled = active bar
        else
            display.drawFrame(bx, by, barWidth, bh);  // outline = inactive bar
    }
}
