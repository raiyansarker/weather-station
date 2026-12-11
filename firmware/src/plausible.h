#pragma once

// Plausibility bounds for the AHT20 / BMP280 readings.
//
// A sensor read can succeed at the I2C level and still carry no data. Six zero
// bytes are a valid AHT20 reply, and through the AHT10/20 transfer function
// (raw * 200 / 0x100000 - 50) they land on exactly -50.0 degC and 0.0 %RH: the
// offset of the formula is also its floor, so a dead read looks like very cold
// weather. A BMP280 whose calibration registers read back as 0xFF -- which is
// what a chip that is absent but still latches its address gives -- reports
// roughly 620 hPa the same way.
//
// Once such a value is only a float in a cache it is indistinguishable from a
// measurement, so it is rejected here, before anything caches or transmits it.
// The bounds are the ones the public API applies in its is_valid predicate
// (api/sql/query.sql), so a reading the firmware accepts is also one the API
// keeps rather than silently dropping.

namespace plausible {

constexpr float TEMP_MIN_C = -40.0f;
constexpr float TEMP_MAX_C = 60.0f;
constexpr float HUMIDITY_MIN_PCT = 0.0f;  // strictly above: 0 % is a dead frame
constexpr float HUMIDITY_MAX_PCT = 100.0f;
constexpr float PRESSURE_MIN_HPA = 800.0f;
constexpr float PRESSURE_MAX_HPA = 1100.0f;

// NaN and +/-inf fail every comparison below, so they need no separate test.
inline bool temperature(float c) {
    return c >= TEMP_MIN_C && c <= TEMP_MAX_C;
}

inline bool humidity(float pct) {
    return pct > HUMIDITY_MIN_PCT && pct <= HUMIDITY_MAX_PCT;
}

inline bool pressure(float hpa) {
    return hpa >= PRESSURE_MIN_HPA && hpa <= PRESSURE_MAX_HPA;
}

// An AHT20 frame is trusted only as a whole: data byte 3 carries the low nibble
// of one field and the high nibble of the other, so a partly zeroed frame
// cannot be split into a good half and a bad half.
inline bool ahtFrame(float tempC, float humidityPct) {
    return temperature(tempC) && humidity(humidityPct);
}

}  // namespace plausible
