#pragma once

#include <stdint.h>

// AHT20 frame decoding, split out from the I2C driver so it can be exercised on
// a host: the two fields share data byte 3, and a shift error there produces
// plausible-looking nonsense rather than an obviously broken value.
//
// data[0] is the status byte, data[1..5] carry both fixed-point fields, using
// the AHT10/AHT20 transfer function:
//
//   RH = rawH * 100 / 2^20        T = rawT * 200 / 2^20 - 50
//
// A frame read while the sensor is still busy holds no measurement, so the
// status bit is checked here rather than trusted, and false is returned.
inline bool aht20DecodeFrame(const uint8_t *data, float &tempC, float &humidityPct) {
    if (data[0] & 0x80) return false;

    // data[3] high nibble finishes humidity, low nibble starts temperature.
    uint32_t rawH = ((uint32_t)data[1] << 12) | ((uint32_t)data[2] << 4) | (data[3] >> 4);
    uint32_t rawT = (((uint32_t)data[3] & 0x0F) << 16) | ((uint32_t)data[4] << 8) | data[5];

    humidityPct = (float)rawH * 100.0f / 1048576.0f;  // 2^20
    tempC = (float)rawT * 200.0f / 1048576.0f - 50.0f;
    return true;
}
