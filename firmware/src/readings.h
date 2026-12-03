#pragma once

#include <Arduino.h>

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
