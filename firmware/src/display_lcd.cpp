#include <Arduino.h>
#include <Wire.h>
#include <LiquidCrystal_I2C.h>

#include "display_lcd.h"
#include "config.h"

namespace {

constexpr int LCD_COLS = 16;
constexpr int LCD_ROWS = 4;

// TODO: geometry/address checks to do when the 16x4 hardware is wired in.
LiquidCrystal_I2C lcd(LCD_I2C_ADDR, LCD_COLS, LCD_ROWS);

}  // namespace

void LcdDisplay::init() {
    Wire.begin(I2C_SDA, I2C_SCL);
    lcd.init();
    lcd.backlight();
    lcd.clear();
}

// Character cells have one font: filter non-ASCII bytes (like the ° in
// "°C") and pad to the full width so stale text is erased without clear().
void LcdDisplay::printLine(int row, const char *text) {
    lcd.setCursor(0, row);
    int col = 0;
    for (const char *p = text; *p && col < LCD_COLS; p++) {
        if ((unsigned char)*p < 0x80) {
            lcd.print(*p);
            col++;
        }
    }
    while (col++ < LCD_COLS) lcd.print(' ');
}

void LcdDisplay::show(const UiPage &page) {
    // Line 0 is the title, lines 1-3 show the first three rows. A page
    // with more rows than the LCD can fit loses the overflow; keep the
    // most important rows early in the page builder.
    printLine(0, page.title);
    for (int i = 0; i < page.rowCount && i < LCD_ROWS - 1; i++)
        printLine(i + 1, page.rows[i].text);
}

void LcdDisplay::showConnecting(const char *ssid, int dots) {
    printLine(0, "Connecting to:");
    printLine(1, ssid);
    // Dots row: animated so the user can see it is alive
    lcd.setCursor(0, 2);
    for (int i = 0; i < LCD_COLS; i++) lcd.print(i < dots ? '.' : ' ');
}
