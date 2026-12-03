#pragma once

// Sensor readings: temperature + humidity (AHT20) and pressure (BMP280).
// Values are dummy until the real drivers are wired in.
void sensorsUpdate();
float sensorsTemperatureC();
float sensorsHumidityPct();
float sensorsPressureHpa();
