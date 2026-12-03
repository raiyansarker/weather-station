#include <Arduino.h>

#include "telemetry.h"

unsigned long telemetryUptimeSec() { return millis() / 1000; }
unsigned telemetryFreeHeapKb() { return ESP.getFreeHeap() / 1024; }
unsigned telemetryHeapSizeKb() { return ESP.getHeapSize() / 1024; }
unsigned telemetryMinFreeHeapKb() { return ESP.getMinFreeHeap() / 1024; }
unsigned telemetryCpuMhz() { return getCpuFrequencyMhz(); }
int telemetryChipTempC() { return (int)temperatureRead(); }
