#pragma once

#include <stdint.h>

// I2C wiring for the display, the AHT20 and the BMP280, all on one bus.
// SDA is GPIO21 and SCL is GPIO22, which is this board's own default
// (variants/doitESP32devkitV1/pins_arduino.h) and what ESP32 I2C guides assume.
// The earlier 22/21 pair was reversed, so a bus wired the conventional way
// looked intermittent instead of dead.
constexpr int I2C_SDA = 21;
constexpr int I2C_SCL = 22;

// ---- Status LEDs ----
// One lamp per link state, highest priority first: red, orange, yellow,
// green. See the "Status LEDs" section of README.md for the ladder.
// Pins 21/22 are I2C, 1/3 are the serial console, 6-11 are SPI flash,
// 34-39 cannot drive an output, 0/2/15 are boot strapping pins.
constexpr int LED_RED_PIN    = 25;
constexpr int LED_ORANGE_PIN = 26;
constexpr int LED_YELLOW_PIN = 27;
constexpr int LED_GREEN_PIN  = 32;
// true: anode to the pin through a resistor, cathode to GND
constexpr bool LED_ACTIVE_HIGH = true;

// ---- Timing ----
constexpr unsigned long DISPLAY_UPDATE_MS = 1000;  // live refresh of the visible screen
constexpr unsigned long SCREEN_DWELL_MS  = 5000;  // time each screen stays up
// While connecting the screen redraws fast so the dots animate
constexpr unsigned long CONNECTING_UPDATE_MS = 400;

// Wi-Fi, device identity, API endpoint and telemetry intervals live in
// data/config.yaml and are compiled in by scripts/gen_config.py as
// src/config_generated.h. See config.example.yaml.
