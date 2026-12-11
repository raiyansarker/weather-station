#pragma once

#include <Arduino.h>

// The AHT20 + BMP280 breakout is detected here: the drivers are started,
// the I2C bus is up afterwards and the cached values are primed.
void readingsBegin();

// Refresh the cached readings. Rate limited internally, so it is cheap to
// call from the display loop; the getters below never touch the bus.
void sensorsUpdate();

float sensorsTemperatureC();
float sensorsHumidityPct();
float sensorsPressureHpa();

unsigned long readingsUptimeSec();
unsigned readingsFreeHeapKb();
unsigned readingsHeapSizeKb();
unsigned readingsMinFreeHeapKb();
unsigned readingsCpuMhz();
int readingsChipTempC();
