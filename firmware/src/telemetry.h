#pragma once

// Live device telemetry: uptime, heap, CPU.
unsigned long telemetryUptimeSec();
unsigned telemetryFreeHeapKb();
unsigned telemetryHeapSizeKb();
unsigned telemetryMinFreeHeapKb();
unsigned telemetryCpuMhz();
int telemetryChipTempC();
