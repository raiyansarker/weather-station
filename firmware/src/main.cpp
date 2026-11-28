#include <Arduino.h>
#include <U8g2lib.h>
#include <Wire.h>
#include <WiFi.h>

// ------------------------------------------------------------------
// Wi-Fi credentials -- EDIT THESE TWO LINES with your network, then flash.
// ------------------------------------------------------------------
const char *WIFI_SSID     = "YOUR_WIFI_NAME";
const char *WIFI_PASSWORD = "YOUR_WIFI_PASSWORD";
// ------------------------------------------------------------------

// I2C OLED display
U8G2_SH1106_128X64_NONAME_F_HW_I2C display(
    U8G2_R0,
    U8X8_PIN_NONE
);

const unsigned long DISPLAY_UPDATE_MS = 1000;  // refresh display every second
unsigned long lastUpdate = 0;
bool wasConnected = false;

// Map RSSI (dBm) to 0-4 signal bars
int rssiToBars(long rssi) {
    if (rssi <= -100) return 0;
    if (rssi > -55) return 4;  // excellent
    if (rssi > -67) return 3;  // good
    if (rssi > -75) return 2;  // fair
    return 1;                  // weak
}

// Draw 0-4 signal-strength bars, bottom-aligned, in a 26x20 box at (x, y)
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

void drawConnectingScreen() {
    display.clearBuffer();

    display.setFont(u8g2_font_6x10_tr);
    display.drawStr(0, 10, "Connecting to:");

    display.setFont(u8g2_font_ncenB14_tr);
    display.drawStr(0, 32, WIFI_SSID);

    // Animated dots so you can see it is alive
    display.setFont(u8g2_font_6x10_tr);
    int dots = (millis() / 400) % 4;
    char buf[8] = {0};
    for (int i = 0; i < dots; i++) buf[i] = '.';
    display.drawStr(0, 55, buf);
}

void drawConnectedScreen() {
    long rssi = WiFi.RSSI();
    int bars = rssiToBars(rssi);

    char rssiStr[16];
    snprintf(rssiStr, sizeof(rssiStr), "%ld dBm", rssi);

    display.clearBuffer();

    // Top: network name
    display.setFont(u8g2_font_6x10_tr);
    display.drawStr(0, 10, WIFI_SSID);

    // Top-right: signal-strength bars
    drawSignalBars(102, 0, bars);

    // Middle: big signal-strength number
    display.setFont(u8g2_font_ncenB18_tr);
    display.drawStr(0, 44, rssiStr);

    // Bottom: device IP address
    display.setFont(u8g2_font_6x10_tr);
    display.drawStr(0, 62, WiFi.localIP().toString().c_str());
}

void setup() {
    Serial.begin(115200);

    // Initialize I2C
    Wire.begin(22, 21);

    // Initialize display
    display.begin();

    // Connect to Wi-Fi (station mode); auto-reconnect if the link drops
    WiFi.mode(WIFI_STA);
    WiFi.setAutoReconnect(true);
    WiFi.begin(WIFI_SSID, WIFI_PASSWORD);

    Serial.print("Connecting to Wi-Fi: ");
    Serial.println(WIFI_SSID);

    // Show the connecting screen right away
    drawConnectingScreen();
    display.sendBuffer();
}

void loop() {
    if (millis() - lastUpdate < DISPLAY_UPDATE_MS) return;
    lastUpdate = millis();

    bool connected = WiFi.status() == WL_CONNECTED;

    if (connected) {
        drawConnectedScreen();

        if (!wasConnected) {
            Serial.print("Connected! IP: ");
            Serial.println(WiFi.localIP());
            wasConnected = true;
        }
        Serial.print("RSSI: ");
        Serial.print(WiFi.RSSI());
        Serial.println(" dBm");
    } else {
        drawConnectingScreen();

        if (wasConnected) {
            Serial.println("Wi-Fi connection lost, reconnecting...");
            wasConnected = false;
        }
    }

    display.sendBuffer();
}
