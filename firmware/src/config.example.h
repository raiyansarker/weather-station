#pragma once

// ------------------------------------------------------------------
// Wi-Fi credentials -- EDIT THESE TWO LINES with your network, then flash.
// ------------------------------------------------------------------
constexpr const char *WIFI_SSID     = "YOUR_WIFI_NAME";
constexpr const char *WIFI_PASSWORD = "YOUR_WIFI_PASSWORD";
// ------------------------------------------------------------------

// ------------------------------------------------------------------
// Cloud/API endpoint for the latency check (HTTPS).
// ------------------------------------------------------------------
constexpr const char *CLOUD_HOST = "api.weather.raiyansarker.com";
constexpr uint16_t CLOUD_PORT = 443;
// ------------------------------------------------------------------

// ---- Timing ----
// One cadence for everything: every 5 s the data refreshes, the cloud is
// probed and the next screen is shown.
constexpr unsigned long TICK_MS            = 5000;
constexpr unsigned long DISPLAY_UPDATE_MS = TICK_MS;
constexpr unsigned long SCREEN_DWELL_MS   = TICK_MS;
constexpr unsigned long PING_INTERVAL_MS  = TICK_MS;
