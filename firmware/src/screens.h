#pragma once

// The rotating UI: a registry of screens, dwell scheduling and the
// Wi-Fi connecting screen. Adding a screen = one entry in screens.cpp.
void screensReset();           // back to the first screen, restart dwell
void screensAdvanceIfDue();    // rotate when SCREEN_DWELL_MS elapsed
void screensDraw();            // draw the current screen
void screensDrawConnecting();  // Wi-Fi down screen
void screensDrawFatal(const char *line1, const char *line2);
