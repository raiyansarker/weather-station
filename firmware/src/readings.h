#pragma once

#include <Arduino.h>

void sensorsUpdate();
float sensorsTemperatureC();
float sensorsHumidityPct();
float sensorsPressureHpa();

unsigned long telemetryUptimeSec();
unsigned telemetryFreeHeapKb();
unsigned telemetryHeapSizeKb();
unsigned telemetryMinFreeHeapKb();
unsigned telemetryCpuMhz();
int telemetryChipTempC();
