#pragma once

#include <stdint.h>

// I2C wiring for the display
constexpr int I2C_SDA = 22;
constexpr int I2C_SCL = 21;

// ---- Timing ----
constexpr unsigned long DISPLAY_UPDATE_MS = 1000;  // live refresh of the visible screen
constexpr unsigned long SCREEN_DWELL_MS  = 5000;  // time each screen stays up
// While connecting the screen redraws fast so the dots animate
constexpr unsigned long CONNECTING_UPDATE_MS = 400;

// Wi-Fi, device identity, API endpoint and telemetry intervals live in
// data/config.yaml and are compiled in by scripts/gen_config.py as
// src/config_generated.h. See config.example.yaml.
