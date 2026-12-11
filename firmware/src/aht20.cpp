#include <Arduino.h>
#include <Wire.h>

#include "aht20.h"
#include "aht20_frame.h"

// AHT20 on the display's I2C bus, address 0x38. Protocol from the AHT20
// datasheet: a 3-byte trigger, a BUSY bit to poll, then 6 data bytes, decoded
// by aht20DecodeFrame() in aht20_frame.h.

namespace {

constexpr uint8_t AHT20_ADDR = 0x38;

constexpr uint8_t CMD_SOFTRESET = 0xBA;
constexpr uint8_t CMD_CALIBRATE = 0xE1;
constexpr uint8_t CMD_TRIGGER = 0xAC;

constexpr uint8_t STATUS_BUSY = 0x80;
constexpr uint8_t STATUS_CALIBRATED = 0x08;

// The datasheet allows 80 ms for a measurement. Past that the frame is not
// coming, and waiting longer only stalls the display and telemetry loops.
constexpr unsigned long MEASURE_TIMEOUT_MS = 100;
constexpr unsigned long POLL_STEP_MS = 5;

bool writeCommand(const uint8_t *cmd, size_t len) {
    Wire.beginTransmission(AHT20_ADDR);
    Wire.write(cmd, len);
    return Wire.endTransmission() == 0;  // 0 = the address was ACKed
}

bool readStatus(uint8_t &status) {
    if (Wire.requestFrom(AHT20_ADDR, (size_t)1) != 1) return false;
    status = (uint8_t)Wire.read();
    return true;
}

// Poll BUSY until clear. A failed status read ends the wait instead of being
// read as "still busy", which is what the Adafruit driver does with 0xFF.
bool waitUntilIdle() {
    unsigned long start = millis();
    for (;;) {
        uint8_t status;
        if (!readStatus(status)) return false;
        if (!(status & STATUS_BUSY)) return true;
        if (millis() - start >= MEASURE_TIMEOUT_MS) return false;
        delay(POLL_STEP_MS);
    }
}

}  // namespace

bool aht20Begin() {
    delay(20);  // power-up settling, as in the datasheet's start-up sequence

    const uint8_t reset[] = {CMD_SOFTRESET};
    if (!writeCommand(reset, sizeof(reset))) return false;
    delay(20);
    if (!waitUntilIdle()) return false;

    // Newer AHT20s may NACK this command, so the calibrated bit read back below
    // is what actually decides whether the sensor is usable.
    const uint8_t calibrate[] = {CMD_CALIBRATE, 0x08, 0x00};
    writeCommand(calibrate, sizeof(calibrate));
    delay(10);
    if (!waitUntilIdle()) return false;

    uint8_t status = 0;
    return readStatus(status) && (status & STATUS_CALIBRATED);
}

bool aht20Read(float &tempC, float &humidityPct) {
    const uint8_t trigger[] = {CMD_TRIGGER, 0x33, 0x00};
    if (!writeCommand(trigger, sizeof(trigger))) return false;

    if (!waitUntilIdle()) return false;

    // 6 data bytes, then a CRC byte this driver does not fetch or verify.
    if (Wire.requestFrom(AHT20_ADDR, (size_t)6) != 6) return false;
    uint8_t data[6];
    for (uint8_t i = 0; i < 6; i++) data[i] = (uint8_t)Wire.read();

    return aht20DecodeFrame(data, tempC, humidityPct);
}
