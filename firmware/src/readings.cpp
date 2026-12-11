#include <Arduino.h>
#include <Wire.h>
#include <math.h>

#include <Adafruit_AHTX0.h>
#include <Adafruit_BMP280.h>

#include "readings.h"
#include "config.h"

// Temperature and humidity come from the AHT20, barometric pressure from the
// BMP280 on the same breakout. Both sit on the display's I2C bus: AHT20 at
// 0x38, BMP280 at 0x76 or 0x77 depending on the board.
//
// Nothing is ever left blank: a field whose sensor has never answered shows the
// synthetic curve the firmware used before the drivers existed (which advances
// with millis(), so it still looks alive on a board with nothing fitted), and a
// sensor that answered once then fails keeps its last good value.

namespace {

Adafruit_AHTX0 aht;
Adafruit_BMP280 bmp;

bool ahtOk = false;
bool bmpOk = false;

// AHT20 needs ~80 ms per measurement; 2 s is plenty for a weather station and
// keeps the bus and the display loop free.
constexpr unsigned long SENSOR_READ_MS = 2000;

// A real value older than this is no longer a measurement of now, so telemetry
// stops using it.
constexpr unsigned long SENSOR_STALE_MS = 15000;

unsigned long lastRead = 0;
bool haveRead = false;

// Whether a sensor has ever produced a value. Until it has, the field keeps
// showing the synthetic curve rather than a constant.
bool haveRealT = false;
bool haveRealH = false;
bool haveRealP = false;
unsigned long lastRealMs = 0;  // last read where all three came from hardware

// Cached, so the getters below are cheap and never block on the bus.
float tempC = 23.5f;
float humPct = 51.0f;
float presHpa = 1012.8f;

void synthetic(float &t, float &h, float &p) {
    float s = millis() / 1000.0f;
    t = 23.5f + 0.6f * sinf(s / 37.0f);
    h = 51.0f + 4.0f * sinf(s / 53.0f);
    p = 1012.8f + 1.5f * sinf(s / 91.0f);
}

}  // namespace

void readingsBegin() {
    Wire.begin(I2C_SDA, I2C_SCL);  // shared with the display, idempotent

    ahtOk = aht.begin(&Wire);

    // 0x76 on most breakouts, 0x77 on the rest; probing both keeps the board
    // working either way.
    bmpOk = bmp.begin(BMP280_ADDRESS_ALT) || bmp.begin(BMP280_ADDRESS);

    Serial.printf("sensors: aht20=%s bmp280=%s\n",
                  ahtOk ? "ok" : "missing", bmpOk ? "ok" : "missing");

    haveRead = false;  // prime the cache now, not on the next tick
    sensorsUpdate();
}

void sensorsUpdate() {
    if (haveRead && millis() - lastRead < SENSOR_READ_MS) return;
    lastRead = millis();
    haveRead = true;

    float st, sh, sp;
    synthetic(st, sh, sp);  // shown until a sensor delivers, and for a missing one

    // A field that already has a real value keeps it when a read fails, so an
    // I2C glitch never swaps a measurement for a made-up curve.
    float t = haveRealT ? tempC : st;
    float h = haveRealH ? humPct : sh;
    float p = haveRealP ? presHpa : sp;

    bool gotT = false, gotH = false, gotP = false;  // from this read only

    if (ahtOk) {
        sensors_event_t humidity, temp;
        if (aht.getEvent(&humidity, &temp)) {
            t = temp.temperature;
            h = humidity.relative_humidity;
            haveRealT = true;
            haveRealH = true;
            gotT = gotH = true;
        }
    } else if (bmpOk) {
        // The BMP280 is compensated internally with its own temperature, so it
        // is only used for the panel temperature when there is no AHT20.
        float bt = bmp.readTemperature();
        if (!isnan(bt)) {
            t = bt;
            haveRealT = true;
            gotT = true;
        }
    }

    if (bmpOk) {
        float bp = bmp.readPressure() / 100.0f;  // Pa -> hPa
        if (!isnan(bp) && bp > 0.0f) {
            p = bp;
            haveRealP = true;
            gotP = true;
        }
    }

    if (isnan(t)) t = st;
    if (isnan(h)) h = sh;
    if (isnan(p)) p = sp;

    if (h < 0.0f) h = 0.0f;
    if (h > 100.0f) h = 100.0f;

    tempC = t;
    humPct = h;
    presHpa = p;
    if (gotT && gotH && gotP) lastRealMs = millis();  // this read was fully real
}

bool readingsAllReal() {
    return haveRealT && haveRealH && haveRealP &&
           millis() - lastRealMs <= SENSOR_STALE_MS;
}

float sensorsTemperatureC() { return tempC; }
float sensorsHumidityPct() { return humPct; }
float sensorsPressureHpa() { return presHpa; }

unsigned long readingsUptimeSec() { return millis() / 1000; }
unsigned readingsFreeHeapKb() { return ESP.getFreeHeap() / 1024; }
unsigned readingsHeapSizeKb() { return ESP.getHeapSize() / 1024; }
unsigned readingsMinFreeHeapKb() { return ESP.getMinFreeHeap() / 1024; }
unsigned readingsCpuMhz() { return getCpuFrequencyMhz(); }
int readingsChipTempC() { return (int)temperatureRead(); }
