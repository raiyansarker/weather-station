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
constexpr unsigned long DISPLAY_UPDATE_MS = 1000;   // data + display refresh
constexpr unsigned long SCREEN_DWELL_MS   = 5000;   // time each screen stays up
constexpr unsigned long PING_INTERVAL_MS  = 10000;  // cloud ping probe interval
