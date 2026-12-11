#pragma once

// Minimal AHT20 temperature/humidity driver for the shared I2C bus.
//
// It exists because the Adafruit AHTX0 driver waits on the BUSY bit without a
// deadline: `while (getStatus() & AHTX0_STATUS_BUSY)`, where getStatus() itself
// returns 0xFF -- which has BUSY set -- when the read fails. A sensor that
// answers its address but not its registers therefore spins the loop task
// forever, at boot inside begin() as well as per read. Every wait here has a
// deadline and every transaction sits behind the Wire timeout, so a broken
// sensor fails the read instead of hanging the device.

// Soft reset, calibrate and check the calibrated bit. False when the sensor is
// absent or does not finish in time; the caller treats that as "not fitted".
bool aht20Begin();

// Trigger one measurement and read it. False on NACK, timeout, or a frame the
// sensor itself flags as invalid. Values are meaningful only when this returns
// true, and even then the caller has to judge plausibility: an all-zero frame
// is a valid reply that the transfer function turns into -50.0 degC / 0.0 %.
bool aht20Read(float &tempC, float &humidityPct);
