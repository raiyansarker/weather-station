#include <Arduino.h>
#include <U8g2lib.h>
#include <Wire.h>

// I2C OLED display
U8G2_SH1106_128X64_NONAME_F_HW_I2C display(
    U8G2_R0,
    U8X8_PIN_NONE
);

void setup() {
    Serial.begin(115200);

    // Initialize I2C
    Wire.begin(22, 21);
    // Wire.begin(21, 22);

    // Initialize display
    display.begin();

    display.clearBuffer();

    display.setFont(u8g2_font_ncenB14_tr);
    display.drawStr(10, 25, "Hello!");

    display.setFont(u8g2_font_6x10_tr);
    display.drawStr(10, 45, "ESP32 is working.");

    display.sendBuffer();

    Serial.println("Display initialized!");
}

void loop() {
    // Nothing needed for now
}
