#pragma once

// ------------------------------------------------------------------
// Wi-Fi credentials -- EDIT THESE TWO LINES with your network, then flash.
// ------------------------------------------------------------------
const char *WIFI_SSID     = "YOUR_WIFI_NAME";
const char *WIFI_PASSWORD = "YOUR_WIFI_PASSWORD";
// ------------------------------------------------------------------

// ------------------------------------------------------------------
// Cloud/API endpoint for the latency check (HTTPS).
// ------------------------------------------------------------------
const char *CLOUD_HOST = "api.weather.raiyansarker.com";
const uint16_t CLOUD_PORT = 443;
// ------------------------------------------------------------------

// ---- Timing ----
const unsigned long DISPLAY_UPDATE_MS = 1000;   // data + display refresh
const unsigned long SCREEN_DWELL_MS   = 5000;   // time each screen stays up
const unsigned long PING_INTERVAL_MS  = 10000;  // cloud ping probe interval
