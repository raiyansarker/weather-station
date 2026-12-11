#include <Arduino.h>
#include <Wire.h>
#include <math.h>

#include <Adafruit_BMP280.h>
#include <SparkFun_Qwiic_Humidity_AHT20.h>

#include "readings.h"
#include "config.h"
#include "plausible.h"

// Temperature and humidity come from the AHT20, barometric pressure from the
// BMP280 on the same breakout. Both sit on the display's I2C bus: AHT20 at
// 0x38, BMP280 at 0x76 or 0x77 depending on the board.
//
// Nothing is ever left blank: a field whose sensor has never answered shows the
// synthetic curve the firmware used before the drivers existed (which advances
// with millis(), so it still looks alive on a board with nothing fitted), and a
// sensor that answered once then fails keeps its last good value.
//
// A value is only accepted if it is physically plausible (see plausible.h):
// a bus fault that reads back as -50 degC / 0 % is not weather, and it must not
// become the "last good value" that later failures keep serving.

namespace {

AHT20 aht;
Adafruit_BMP280 bmp;

bool ahtOk = false;
bool bmpOk = false;

// AHT20 needs ~80 ms per measurement; 2 s is plenty for a weather station and
// keeps the bus and the display loop free.
constexpr unsigned long SENSOR_READ_MS = 2000;

// The datasheet allows 80 ms for a conversion; poll a little past that and then
// give up, so a half-dead sensor costs a stalled frame rather than the loop.
constexpr unsigned long AHT20_WAIT_MS = 120;
constexpr unsigned long AHT20_POLL_MS = 5;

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

// One Serial line per state change, never one per read.
bool rejectingAht = false;
bool rejectingBmp = false;

// SparkFun's getTemperature() and getHumidity() each start their own
// measurement behind an unbounded `while (isBusy())`, so the sequence is driven
// here instead: available() triggers one measurement, the wait has a deadline,
// and both values then come out of that single frame (readData() has already
// marked them fresh, so the getters do not measure again).
bool readAhtFrame(float &t, float &h) {
    unsigned long start = millis();
    while (millis() - start < AHT20_WAIT_MS) {
        if (aht.available()) {
            t = aht.getTemperature();
            h = aht.getHumidity();
            return true;
        }
        delay(AHT20_POLL_MS);
    }
    return false;
}

// Boot-time probe of the shared bus: the one line that says whether a device
// answers at all, which is exactly what a "missing" sensor report needs.
void logI2cScan() {
    Serial.print("i2c: scan");
    int found = 0;
    for (uint8_t addr = 0x08; addr < 0x78; addr++) {
        Wire.beginTransmission(addr);
        if (Wire.endTransmission() == 0) {
            Serial.printf(" 0x%02X", addr);
            found++;
        }
    }
    if (found == 0) Serial.print(" (nothing answered)");
    Serial.println();
}

void synthetic(float &t, float &h, float &p) {
    float s = millis() / 1000.0f;
    t = 23.5f + 0.6f * sinf(s / 37.0f);
    h = 51.0f + 4.0f * sinf(s / 53.0f);
    p = 1012.8f + 1.5f * sinf(s / 91.0f);
}

}  // namespace

void readingsBegin() {
    Wire.begin(I2C_SDA, I2C_SCL);  // shared with the display, idempotent

    ahtOk = aht.begin(Wire);

    // 0x76 on most breakouts, 0x77 on the rest; probing both keeps the board
    // working either way.
    bmpOk = bmp.begin(BMP280_ADDRESS_ALT) || bmp.begin(BMP280_ADDRESS);

    Serial.printf("sensors: aht20=%s bmp280=%s\n",
                  ahtOk ? "ok" : "missing", bmpOk ? "ok" : "missing");
    if (!ahtOk) Serial.printf("i2c: aht20 status byte 0x%02X (0x38)\n", aht.getStatus());
    logI2cScan();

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
        float at, ah;
        if (readAhtFrame(at, ah)) {
            if (plausible::ahtFrame(at, ah)) {
                if (rejectingAht) {
                    rejectingAht = false;
                    Serial.println("sensors: aht20 frame plausible again");
                }
                t = at;
                h = ah;
                haveRealT = true;
                haveRealH = true;
                gotT = gotH = true;
            } else if (!rejectingAht) {
                // Most often all six data bytes came back zero, which the
                // transfer function turns into -50.0 degC / 0.0 %: the sensor
                // answered its address but not with a measurement.
                rejectingAht = true;
                Serial.printf("sensors: aht20 frame rejected t=%.1f h=%.1f\n", at, ah);
            }
        }
        // Either way the fields keep their last good value: a rejected frame is
        // never cached and never reaches telemetry, and a NACK or a timeout is
        // silent here because the "held back" line in uplink.cpp already says
        // there is no real reading.
    } else if (bmpOk) {
        // The BMP280 is compensated internally with its own temperature, so it
        // is only used for the panel temperature when there is no AHT20.
        float bt = bmp.readTemperature();
        if (plausible::temperature(bt)) {
            t = bt;
            haveRealT = true;
            gotT = true;
        }
    }

    if (bmpOk) {
        float bp = bmp.readPressure() / 100.0f;  // Pa -> hPa
        if (plausible::pressure(bp)) {
            if (rejectingBmp) {
                rejectingBmp = false;
                Serial.println("sensors: bmp280 pressure plausible again");
            }
            p = bp;
            haveRealP = true;
            gotP = true;
        } else if (!rejectingBmp) {
            // 0 hPa is the driver's own divide-by-zero answer; the ~620 hPa
            // readings come from calibration registers that read back as 0xFF.
            rejectingBmp = true;
            Serial.printf("sensors: bmp280 pressure rejected %.1f hPa\n", bp);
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
