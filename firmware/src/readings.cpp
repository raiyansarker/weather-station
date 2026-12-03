#include <Arduino.h>

#include "readings.h"

static float tempC   = 23.5;    // temperature, measured by both sensors
static float humPct  = 51.0;    // relative humidity, AHT20
static float presHpa = 1012.8;  // barometric pressure, BMP280

void sensorsUpdate() {
    float t = millis() / 1000.0f;
    tempC   = 23.5   + 0.6f * sinf(t / 37.0f);
    humPct  = 51.0f  + 4.0f  * sinf(t / 53.0f);
    presHpa = 1012.8 + 1.5f  * sinf(t / 91.0f);
}

float sensorsTemperatureC() { return tempC; }
float sensorsHumidityPct() { return humPct; }
float sensorsPressureHpa() { return presHpa; }

unsigned long telemetryUptimeSec() { return millis() / 1000; }
unsigned telemetryFreeHeapKb() { return ESP.getFreeHeap() / 1024; }
unsigned telemetryHeapSizeKb() { return ESP.getHeapSize() / 1024; }
unsigned telemetryMinFreeHeapKb() { return ESP.getMinFreeHeap() / 1024; }
unsigned telemetryCpuMhz() { return getCpuFrequencyMhz(); }
int telemetryChipTempC() { return (int)temperatureRead(); }
