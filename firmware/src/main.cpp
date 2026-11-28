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

// ------------------------------------------------------------------
// Cloud/API endpoint for the latency check. Point this at your Go API
// server (config.example.yaml listens on port 8000).
// ------------------------------------------------------------------
const char *CLOUD_HOST = "192.168.1.10";  // TODO: your API server's LAN IP
const uint16_t CLOUD_PORT = 8000;
// ------------------------------------------------------------------

// I2C OLED display
U8G2_SH1106_128X64_NONAME_F_HW_I2C display(
    U8G2_R0,
    U8X8_PIN_NONE
);

const unsigned long DISPLAY_UPDATE_MS = 1000;  // refresh display every second
const unsigned long SCREEN_DWELL_MS  = 5000;  // time each screen stays visible

// ---- Screens ----
enum ScreenId {
    SCREEN_SENSORS = 0,
    SCREEN_NETWORK = 1,
    SCREEN_DEVICE  = 2,
    SCREEN_COUNT    = 3
};

int currentScreen = SCREEN_SENSORS;
unsigned long lastSwitch = 0;

unsigned long lastUpdate = 0;
bool wasConnected = false;

// ---- Sensor readings (dummy data until AHT20/BMP280 drivers are wired in) ----
float tempC   = 23.5;    // temperature, measured by both AHT20 and BMP280
float humPct  = 51.0;    // relative humidity, AHT20
float presHpa = 1012.8;  // barometric pressure, BMP280

// Slowly drifting values so the screen looks alive; replaced by real reads later
void updateSensorReadings() {
    float t = millis() / 1000.0f;
    tempC   = 23.5   + 0.6f * sinf(t / 37.0f);
    humPct  = 51.0f  + 4.0f  * sinf(t / 53.0f);
    presHpa = 1012.8 + 1.5f  * sinf(t / 91.0f);
}

// ---- Cloud ping ----
// Measures the TCP handshake round-trip to the API server; the WebSocket
// heartbeat will replace this once the device talks to the cloud for real.
long pingMs = -1;  // latest round-trip in ms, -1 = unknown/unreachable
unsigned long lastPing = 0;
const unsigned long PING_INTERVAL_MS = 10000;  // probe every 10 s

void probeCloudPing() {
    WiFiClient client;
    unsigned long t0 = micros();
    bool ok = client.connect(CLOUD_HOST, CLOUD_PORT, 1500);  // 1.5 s timeout
    unsigned long rttUs = micros() - t0;
    client.stop();

    pingMs = ok ? (long)(rttUs / 1000UL) : -1;

    if (ok)
        Serial.printf("Cloud ping: %ld ms\n", pingMs);
    else
        Serial.printf("Cloud ping: unreachable (%s:%u)\n", CLOUD_HOST, CLOUD_PORT);
}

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

// Title bar: screen name on the left, page dots on the right
void drawHeader(const char *title) {
    display.setFont(u8g2_font_6x10_tr);
    display.drawStr(0, 10, title);

    for (int i = 0; i < SCREEN_COUNT; i++) {
        int cx = 108 + i * 9;  // dots at x = 108, 117, 126
        if (i == currentScreen)
            display.drawDisc(cx, 6, 2);
        else
            display.drawCircle(cx, 6, 2);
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

// Draw the current screen (filled in one feature at a time)
void drawCurrentScreen() {
    display.clearBuffer();

    switch (currentScreen) {
        case SCREEN_SENSORS:
            drawHeader("SENSORS");

            {
                char line[24];

                // Big temperature reading
                display.setFont(u8g2_font_ncenB18_te);
                snprintf(line, sizeof(line), "%.1f °C", tempC);
                display.drawUTF8(0, 36, line);

                // Humidity (AHT20) and pressure (BMP280)
                display.setFont(u8g2_font_6x10_tr);
                snprintf(line, sizeof(line), "HUM %.1f %%", humPct);
                display.drawStr(0, 50, line);
                snprintf(line, sizeof(line), "PRS %.1f hPa", presHpa);
                display.drawStr(0, 63, line);
            }
            break;
        case SCREEN_NETWORK: {
            drawHeader("NETWORK");

            char line[20];

            // Network name
            display.setFont(u8g2_font_6x10_tr);
            display.drawStr(0, 23, WIFI_SSID);

            // Signal strength, big, with bars at the right
            long rssi = WiFi.RSSI();
            snprintf(line, sizeof(line), "%ld dBm", rssi);
            display.setFont(u8g2_font_ncenB14_tr);
            display.drawStr(0, 44, line);
            drawSignalBars(100, 28, rssiToBars(rssi));

            // Address info and cloud latency
            display.setFont(u8g2_font_5x7_tr);
            snprintf(line, sizeof(line), "IP %s", WiFi.localIP().toString().c_str());
            display.drawStr(0, 54, line);
            if (pingMs >= 0)
                snprintf(line, sizeof(line), "PING %ld ms", pingMs);
            else
                snprintf(line, sizeof(line), "PING --");
            display.drawStr(0, 63, line);
            break;
        }
        case SCREEN_DEVICE: {
            drawHeader("DEVICE");

            char line[24];

            display.setFont(u8g2_font_6x10_tr);

            // Uptime since boot
            unsigned long up = millis() / 1000;
            snprintf(line, sizeof(line), "UP %lud %02lu:%02lu:%02lu",
                     up / 86400, (up % 86400) / 3600, (up % 3600) / 60, up % 60);
            display.drawStr(0, 24, line);

            // Heap usage: free out of total
            snprintf(line, sizeof(line), "RAM %u/%u KB",
                     (unsigned)(ESP.getFreeHeap() / 1024),
                     (unsigned)(ESP.getHeapSize() / 1024));
            display.drawStr(0, 37, line);

            // Lowest free heap seen since boot
            snprintf(line, sizeof(line), "MIN FREE %u KB",
                     (unsigned)(ESP.getMinFreeHeap() / 1024));
            display.drawStr(0, 50, line);

            // CPU frequency and chip temperature
            snprintf(line, sizeof(line), "CPU %uMHz %dC",
                     (unsigned)getCpuFrequencyMhz(), (int)temperatureRead());
            display.drawStr(0, 63, line);
            break;
        }
    }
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

    if (!connected) {
        drawConnectingScreen();

        if (wasConnected) {
            Serial.println("Wi-Fi connection lost, reconnecting...");
            wasConnected = false;
        }
    } else {
        if (!wasConnected) {
            Serial.print("Connected! IP: ");
            Serial.println(WiFi.localIP());
            wasConnected = true;
            lastSwitch = millis();  // start on the first screen
            currentScreen = SCREEN_SENSORS;
        }

        // Rotate to the next screen when the dwell time is up
        if (millis() - lastSwitch >= SCREEN_DWELL_MS) {
            lastSwitch = millis();
            currentScreen = (currentScreen + 1) % SCREEN_COUNT;
        }

        // Probe the cloud endpoint on its own schedule (blocks up to 1.5 s)
        if (millis() - lastPing >= PING_INTERVAL_MS) {
            lastPing = millis();
            probeCloudPing();
        }

        updateSensorReadings();
        drawCurrentScreen();

        Serial.print("RSSI: ");
        Serial.print(WiFi.RSSI());
        Serial.println(" dBm");
    }

    display.sendBuffer();
}
